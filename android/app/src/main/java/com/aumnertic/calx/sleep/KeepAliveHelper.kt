package com.aumnertic.calx.sleep

import android.Manifest
import android.content.ComponentName
import android.content.Context
import android.content.Intent
import android.content.pm.PackageManager
import android.net.Uri
import android.os.Build
import android.os.PowerManager
import android.provider.Settings
import androidx.core.content.ContextCompat
import java.util.Locale

/**
 * Background keep-alive permission & OEM battery/autostart navigation helpers.
 */
object KeepAliveHelper {

    fun isIgnoringBatteryOptimizations(context: Context): Boolean {
        val pm = context.getSystemService(Context.POWER_SERVICE) as? PowerManager ?: return false
        return runCatching { pm.isIgnoringBatteryOptimizations(context.packageName) }.getOrDefault(false)
    }

    fun hasNotificationPermission(context: Context): Boolean {
        if (Build.VERSION.SDK_INT < Build.VERSION_CODES.TIRAMISU) return true
        return ContextCompat.checkSelfPermission(
            context,
            Manifest.permission.POST_NOTIFICATIONS,
        ) == PackageManager.PERMISSION_GRANTED
    }

    fun createBatteryWhitelistIntent(context: Context): Intent {
        val pm = context.packageManager
        val direct = Intent(Settings.ACTION_REQUEST_IGNORE_BATTERY_OPTIMIZATIONS).apply {
            data = Uri.parse("package:${context.packageName}")
        }
        if (direct.resolveActivity(pm) != null) {
            return direct
        }
        val listSettings = Intent(Settings.ACTION_IGNORE_BATTERY_OPTIMIZATION_SETTINGS)
        if (listSettings.resolveActivity(pm) != null) {
            return listSettings
        }
        return createAppDetailsIntent(context)
    }

    fun createAutoStartSettingsIntent(context: Context): Intent {
        val pm = context.packageManager
        val candidates = listOf(
            // Xiaomi / Redmi / POCO (MIUI / HyperOS)
            ComponentName(
                "com.miui.securitycenter",
                "com.miui.permcenter.autostart.AutoStartManagementActivity",
            ),
            ComponentName(
                "com.miui.securitycenter",
                "com.miui.powercenter.PowerSettings",
            ),
            // Huawei / Honor (EMUI / MagicOS)
            ComponentName(
                "com.huawei.systemmanager",
                "com.huawei.systemmanager.startupmgr.ui.StartupNormalAppListActivity",
            ),
            ComponentName(
                "com.huawei.systemmanager",
                "com.huawei.systemmanager.optimize.process.ProtectActivity",
            ),
            ComponentName(
                "com.hihonor.systemmanager",
                "com.hihonor.systemmanager.startupmgr.ui.StartupNormalAppListActivity",
            ),
            // OPPO / Realme / OnePlus (ColorOS / OxygenOS)
            ComponentName(
                "com.coloros.safecenter",
                "com.coloros.safecenter.permission.startup.StartupAppListActivity",
            ),
            ComponentName(
                "com.oplus.safecenter",
                "com.oplus.safecenter.permission.startup.StartupAppListActivity",
            ),
            ComponentName(
                "com.oppo.safe",
                "com.oppo.safe.permission.startup.StartupAppListActivity",
            ),
            ComponentName(
                "com.oneplus.security",
                "com.oneplus.security.chainlaunch.view.ChainLaunchAppListActivity",
            ),
            // vivo / iQOO (OriginOS / FuntouchOS)
            ComponentName(
                "com.iqoo.secure",
                "com.iqoo.secure.ui.phoneoptimize.BgStartUpManager",
            ),
            ComponentName(
                "com.vivo.permissionmanager",
                "com.vivo.permissionmanager.activity.BgStartUpManagerActivity",
            ),
            // Samsung (One UI)
            ComponentName(
                "com.samsung.android.lool",
                "com.samsung.android.sm.battery.ui.BatteryActivity",
            ),
            ComponentName(
                "com.samsung.android.sm",
                "com.samsung.android.sm.battery.ui.BatteryActivity",
            ),
        )

        for (component in candidates) {
            val intent = Intent().apply {
                this.component = component
                addFlags(Intent.FLAG_ACTIVITY_NEW_TASK)
            }
            if (intent.resolveActivity(pm) != null) {
                return intent
            }
        }
        return createAppDetailsIntent(context)
    }

    fun manufacturerLabel(): String {
        val raw = (Build.MANUFACTURER ?: "").trim()
        return when (raw.lowercase(Locale.ROOT)) {
            "xiaomi", "redmi", "poco" -> "小米 / HyperOS"
            "huawei" -> "华为 / HarmonyOS"
            "honor" -> "荣耀 / MagicOS"
            "oppo", "realme" -> "OPPO / ColorOS"
            "oneplus" -> "一加 / ColorOS"
            "vivo", "iqoo" -> "vivo / OriginOS"
            "samsung" -> "三星 / One UI"
            "google" -> "Google Pixel"
            "meizu" -> "魅族 / Flyme"
            "asus" -> "华硕"
            "sony" -> "索尼"
            "motorola", "lenovo" -> "摩托罗拉 / 联想"
            else -> if (raw.isNotEmpty()) raw else "Android"
        }
    }

    private fun createAppDetailsIntent(context: Context): Intent =
        Intent(Settings.ACTION_APPLICATION_DETAILS_SETTINGS).apply {
            data = Uri.parse("package:${context.packageName}")
            addFlags(Intent.FLAG_ACTIVITY_NEW_TASK)
        }
}
