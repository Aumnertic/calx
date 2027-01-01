package com.aumnertic.calx

import android.Manifest
import android.os.Build
import android.os.Bundle
import androidx.activity.ComponentActivity
import androidx.activity.compose.setContent
import androidx.activity.enableEdgeToEdge
import androidx.activity.result.contract.ActivityResultContracts
import androidx.lifecycle.ViewModelProvider
import com.aumnertic.calx.data.CalxRepository
import com.aumnertic.calx.sleep.KeepAliveHelper
import com.aumnertic.calx.sleep.SleepMonitorService
import com.aumnertic.calx.sleep.SleepSyncWorker
import com.aumnertic.calx.ui.CalxApp
import com.aumnertic.calx.ui.CalxViewModel

class MainActivity : ComponentActivity() {

    private lateinit var calxViewModel: CalxViewModel

    private val notificationPermissionLauncher = registerForActivityResult(
        ActivityResultContracts.RequestPermission()
    ) {
        if (::calxViewModel.isInitialized) {
            calxViewModel.refreshKeepAliveStatus()
        }
    }

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        enableEdgeToEdge()

        calxViewModel = ViewModelProvider(this)[CalxViewModel::class.java]

        // Always keep periodic watchdog armed for background service recovery & offline sleep sync.
        SleepSyncWorker.schedulePeriodicWatchdog(applicationContext)

        val repo = CalxRepository.getInstance(applicationContext)
        if (repo.isServiceEnabled() && repo.getCachedSettings().autoSleepEnabled) {
            if (!KeepAliveHelper.hasNotificationPermission(this)) {
                requestNotificationsIfNeeded()
            }
            if (!SleepMonitorService.isRunning.value) {
                runCatching { SleepMonitorService.start(applicationContext) }
            }
            if (!KeepAliveHelper.isIgnoringBatteryOptimizations(this) && !repo.hasPromptedBatteryWhitelist()) {
                repo.setPromptedBatteryWhitelist(true)
                requestBatteryWhitelist()
            }
        }

        setContent {
            CalxApp(
                viewModel = calxViewModel,
                onRequestNotificationPermission = { requestNotificationsIfNeeded() },
                onRequestBatteryWhitelist = { requestBatteryWhitelist() },
                onOpenAutoStartSettings = { openAutoStartSettings() },
            )
        }
    }

    override fun onResume() {
        super.onResume()
        if (::calxViewModel.isInitialized) {
            calxViewModel.onAppResumed()
        }
    }

    private fun requestNotificationsIfNeeded() {
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.TIRAMISU &&
            !KeepAliveHelper.hasNotificationPermission(this)
        ) {
            notificationPermissionLauncher.launch(Manifest.permission.POST_NOTIFICATIONS)
        }
    }

    private fun requestBatteryWhitelist() {
        runCatching {
            startActivity(KeepAliveHelper.createBatteryWhitelistIntent(this))
        }
    }

    private fun openAutoStartSettings() {
        runCatching {
            startActivity(KeepAliveHelper.createAutoStartSettingsIntent(this))
        }
    }
}
