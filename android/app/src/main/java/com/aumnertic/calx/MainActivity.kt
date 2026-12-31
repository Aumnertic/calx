package com.aumnertic.calx

import android.Manifest
import android.content.pm.PackageManager
import android.os.Build
import android.os.Bundle
import androidx.activity.ComponentActivity
import androidx.activity.compose.setContent
import androidx.activity.enableEdgeToEdge
import androidx.activity.result.contract.ActivityResultContracts
import androidx.core.content.ContextCompat
import com.aumnertic.calx.data.CalxRepository
import com.aumnertic.calx.sleep.SleepMonitorService
import com.aumnertic.calx.ui.CalxApp

class MainActivity : ComponentActivity() {

    private val notificationPermissionLauncher = registerForActivityResult(
        ActivityResultContracts.RequestPermission()
    ) { /* User may accept or decline silent FGS notification; service still respects preference. */ }

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        enableEdgeToEdge()

        // Resume background sleep monitor if enabled in preferences.
        val repo = CalxRepository.getInstance(applicationContext)
        if (repo.isServiceEnabled() && repo.getCachedSettings().autoSleepEnabled && !SleepMonitorService.isRunning.value) {
            runCatching { SleepMonitorService.start(applicationContext) }
        }

        setContent {
            CalxApp(
                onRequestNotificationPermission = { requestNotificationsIfNeeded() },
            )
        }
    }

    private fun requestNotificationsIfNeeded() {
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.TIRAMISU) {
            val granted = ContextCompat.checkSelfPermission(
                this,
                Manifest.permission.POST_NOTIFICATIONS,
            ) == PackageManager.PERMISSION_GRANTED
            if (!granted) {
                notificationPermissionLauncher.launch(Manifest.permission.POST_NOTIFICATIONS)
            }
        }
    }
}
