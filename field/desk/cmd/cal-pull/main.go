// Command cal-pull requests a read-only snapshot from a user-selected calx
// instance. No endpoints are hardcoded, and no authorizations enter the client.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/Aumnertic/calx/field/desk/internal/calfeed"
)

type options struct {
	endpoint, socket, source, out string
	since                         int64
}

func (o options) client() (*http.Client, string, error) {
	if (o.endpoint == "") == (o.socket == "") || o.since < 0 || !calfeed.ValidSource(o.source) {
		return nil, "", errors.New("请选择一个 -url 或 -socket，并指定有效来源与非负游标")
	}
	t := http.DefaultTransport.(*http.Transport).Clone()
	t.Proxy = nil
	base := "http://localhost"
	if o.socket != "" {
		if !filepath.IsAbs(o.socket) {
			return nil, "", errors.New("套接字路径必须是绝对路径")
		}
		t.DialContext = func(ctx context.Context, _, _ string) (net.Conn, error) {
			return (&net.Dialer{}).DialContext(ctx, "unix", o.socket)
		}
	} else {
		u, err := url.Parse(o.endpoint)
		if err != nil || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" || strings.Contains(o.endpoint, "#") {
			return nil, "", errors.New("地址只允许服务的基础 URL，不要在地址中放凭据或参数")
		}
		localhost := u.Hostname() == "localhost" || net.ParseIP(u.Hostname()).IsLoopback()
		if u.Scheme != "https" && !(u.Scheme == "http" && localhost) {
			return nil, "", errors.New("非回环地址需要 HTTPS")
		}
		base = strings.TrimRight(u.String(), "/")
	}
	return &http.Client{Transport: t, Timeout: 30 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}, base, nil
}

func pull(ctx context.Context, o options, token string) (calfeed.Archive, error) {
	a := calfeed.Archive{Format: calfeed.Format, Source: o.source, Since: o.since}
	c, base, err := o.client()
	if err != nil {
		return a, err
	}
	defer c.CloseIdleConnections()
	after, remaining := o.since, int64(calfeed.Limit)
	// Current calx returns all five sets in one transaction. A server emitting
	// has_more can instead produce cursor-bounded batches with the same contract.
	for i := 0; i < calfeed.MaxPages; i++ {
		path := base + "/v1/sync?updated_since_ms=" + strconv.FormatInt(after, 10)
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, path, nil)
		if err != nil {
			return a, errors.New("无法构造读取请求")
		}
		req.Header.Set("Accept", "application/json")
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		resp, err := c.Do(req)
		if err != nil {
			return a, errors.New("读取 calx 失败，请检查服务地址、TLS 证书和连接状态")
		}
		if resp.StatusCode != http.StatusOK {
			_ = resp.Body.Close()
			return a, fmt.Errorf("calx 返回 HTTP %d，未保存任何数据", resp.StatusCode)
		}
		raw, readErr := io.ReadAll(io.LimitReader(resp.Body, remaining+1))
		_ = resp.Body.Close()
		if readErr != nil {
			return a, errors.New("读取快照未完成")
		}
		remaining -= int64(len(raw))
		if remaining < 0 {
			return a, errors.New("数据超过 15 MiB，请减小批次")
		}
		var p calfeed.Page
		if json.Unmarshal(raw, &p) != nil {
			return a, errors.New("calx 返回的不是有效的快照")
		}
		if err = p.Validate(after); err != nil {
			return a, err
		}
		a.Pages = append(a.Pages, p)
		if !p.More {
			return a, nil
		}
		after = *p.Cursor
	}
	return a, errors.New("快照分批超出上限")
}

func publish(destination string, a calfeed.Archive) error {
	if err := a.Validate(); err != nil {
		return err
	}
	data, err := json.Marshal(a)
	if err != nil {
		return err
	}
	if len(data) > calfeed.Limit {
		return errors.New("归档超过 15 MiB")
	}
	out, err := os.CreateTemp(filepath.Dir(destination), ".cal-pull-*")
	if err != nil {
		return err
	}
	defer os.Remove(out.Name())
	if _, err = out.Write(data); err == nil {
		err = out.Sync()
	}
	if e := out.Close(); err == nil {
		err = e
	}
	if err != nil {
		return err
	}
	// Link publishes the fully written file without replacing any existing path.
	if err := os.Link(out.Name(), destination); err != nil {
		if errors.Is(err, os.ErrExist) {
			return errors.New("输出文件已存在，请更换文件名")
		}
		return err
	}
	return nil
}

func run() error {
	o := options{}
	flag.StringVar(&o.endpoint, "url", "", "calx 服务地址，回环 HTTP 或 HTTPS")
	flag.StringVar(&o.socket, "socket", "", "calx Unix 套接字绝对路径")
	flag.StringVar(&o.source, "source", "main", "给这个数据源指定稳定的短名称")
	flag.Int64Var(&o.since, "since", 0, "上次合并成功后的 cursor_ms")
	flag.StringVar(&o.out, "out", "", "新建的 JSON 文件路径")
	flag.Parse()
	if flag.NArg() != 0 || !strings.HasSuffix(strings.ToLower(o.out), ".json") {
		return errors.New("请指定 -out 文件名.json")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	a, err := pull(ctx, o, os.Getenv("AUMN_CAL_TOKEN"))
	if err != nil {
		return err
	}
	if err = publish(o.out, a); err != nil {
		return err
	}
	fmt.Printf("已保存 %d 批数据。本次游标 %d，仅在工作区确认合并后用作下一次起点。\n", len(a.Pages), *a.Pages[len(a.Pages)-1].Cursor)
	return nil
}
func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
