# Calx 3.0 Android App

Native Kotlin + Jetpack Compose companion client for **Calx 3.0**, featuring the full execution-flow workspace (`NowPanel`, ranked task queue, nonlinear multi-day timeline, defer-past-DDL safeguard) and a deterministic **Smart Auto-Sleep Engine** running in a low-priority foreground service.

## Architecture

- `com.aumnertic.calx.data`
  - `CalxModels.kt` — Zero-bloat Kotlin data models + `org.json` codec matching the Calx 3.0 REST API (`/v1/flow`, `/v1/todos`, `/v1/settings`, `/v1/sleep`).
  - `CalxPreferences.kt` — `SharedPreferences` storage for server URL, Bearer token, cached `FlowSettings`, recent sleep logs, and offline upload retry queue.
  - `CalxApiClient.kt` — Lightweight `HttpURLConnection` REST client with Bearer auth and `Idempotency-Key` support.
  - `CalxRepository.kt` — Suspend repository unifying network calls, local sleep logging, and offline retry flushing.
- `com.aumnertic.calx.sleep`
  - `SleepDetector.kt` — Pure deterministic Kotlin state machine (zero Android framework imports) implementing:
    - Core formula: `sleepStartMs = screenOffAtMs + lieInBedMins * 60_000`, `wakeAtMs = confirmedWakeMs` (`sleepStartMs < wakeAtMs`).
    - **Rule 1**: Rejects screen-offs outside `[expectedBedtime - 120m, expectedBedtime + 360m]`.
    - **Rule 2**: Pre-bedtime grace window `[bedtime - 120m, bedtime)` only qualifies if screen stays continuously off past `expectedBedtimeMin` and total off duration `>= minSleepScreenOffMins`.
    - **Rule 3**: Short evening screen-offs (`< 150m` ending within `[bedtime, bedtime + 210m]`) followed by `>= 15m` sustained active usage are discarded as normal pre-bedtime screen-off.
    - **Rule 4**: Post-wake daytime guard ignores daytime screen-offs (e.g. 10:00–12:00) once night wake is confirmed.
    - **Multi-signal alarm & back-to-sleep ("回笼觉") filter**: Ignores lock-screen-only wakes (`ScreenOn` without `UserUnlocked`), merges brief unlocks (`<= 4m`) followed by `>= 15m` screen-off into the same session, requires stronger wake confirmation near scheduled alarms, and emits deterministic `externalId = "android-sleep-${screenOffAtMs}"` for idempotent server upsert.
  - `SleepMonitorService.kt`, `SleepSyncWorker.kt`, `KeepAliveHelper.kt`, `ScreenStateReceiver.kt`, `BootReceiver.kt` — Silent `IMPORTANCE_LOW` `FOREGROUND_SERVICE_TYPE_SPECIAL_USE` service with persisted detector state across OEM kills, `ConnectivityManager` network-return sync + `WorkManager` guaranteed retry for overnight airplane-mode resilience, periodic 30m keep-alive watchdog, and one-tap battery whitelist / OEM autostart helpers.
- `com.aumnertic.calx.ui` — Quiet Editorial Material 3 Jetpack Compose UI (Dark/Light parity).

## Build & Test

### Android Studio / Gradle (with Android SDK 35 + JDK 17+)
```bash
cd android
./gradlew testDebugUnitTest      # Run SleepDetectorTest & CalxModelsTest
./gradlew assembleDebug          # Build debug APK
```

### Server Configuration
1. Open **Settings** in the app.
2. Enter your Calx server URL (e.g. `https://calx.example.com` or `http://10.0.2.2:8080` on Android Emulator) and your **Bearer Token** (`tokens.human` / API token from `calx.toml`).
3. Tap **测试连接** to verify connectivity and sync automation settings.

### Reliability Tip for Background Sleep Monitoring
To prevent aggressive OEM battery killers (MIUI / HyperOS, ColorOS, OriginOS, OneUI) from stopping `SleepMonitorService` overnight, set Calx battery usage to **Unrestricted / 无限制** in Android App Info.
