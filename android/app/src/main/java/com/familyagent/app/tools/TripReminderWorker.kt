package com.familyagent.app.tools

import android.Manifest
import android.app.NotificationChannel
import android.app.NotificationManager
import android.app.PendingIntent
import android.content.Context
import android.content.Intent
import android.content.pm.PackageManager
import android.os.Build
import androidx.core.app.NotificationCompat
import androidx.core.app.NotificationManagerCompat
import androidx.core.content.ContextCompat
import androidx.work.Constraints
import androidx.work.CoroutineWorker
import androidx.work.ExistingPeriodicWorkPolicy
import androidx.work.NetworkType
import androidx.work.PeriodicWorkRequestBuilder
import androidx.work.WorkManager
import androidx.work.WorkerParameters
import com.familyagent.app.MainActivity
import com.familyagent.app.data.ApiClient
import com.familyagent.app.data.SessionStore
import java.util.concurrent.TimeUnit

/**
 * Battery-friendly local WorkManager job (no FCM/cloud push dependency) that checks upcoming
 * family trips (today & tomorrow) with live destination weather and fires a local reminder once per day.
 */
class TripReminderWorker(
    appContext: Context,
    params: WorkerParameters
) : CoroutineWorker(appContext, params) {

    override suspend fun doWork(): Result {
        val store = SessionStore(applicationContext)
        if (!store.load().isPaired) return Result.success()

        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.TIRAMISU &&
            ContextCompat.checkSelfPermission(applicationContext, Manifest.permission.POST_NOTIFICATIONS) != PackageManager.PERMISSION_GRANTED
        ) {
            return Result.success()
        }

        val api = ApiClient(store)
        val reminders = runCatching { api.fetchUpcomingReminders() }.getOrElse { return Result.success() }
        if (reminders.isEmpty()) return Result.success()

        ensureChannel(applicationContext)
        val notifiedPrefs = applicationContext.getSharedPreferences("fa_trip_notified", Context.MODE_PRIVATE)

        reminders.forEach { r ->
            val dedupKey = "${r.tripId}_${r.tripDate}_${r.daysUntil}"
            if (notifiedPrefs.getBoolean(dedupKey, false)) return@forEach

            val whenLabel = if (r.daysUntil == 0) "今天出行" else "明天出行"
            val title = "✈️ $whenLabel：${r.title}"
            val route = listOf(r.origin, r.destination).filter { it.isNotBlank() }.joinToString(" → ")
            val bodyParts = buildList {
                if (route.isNotBlank() || r.trainOrFlight.isNotBlank()) {
                    add("$route ${r.trainOrFlight}".trim())
                }
                if (r.details.isNotBlank()) add(r.details)
                if (r.weatherSummary.isNotBlank()) add("目的地天气：${r.weatherSummary}")
            }
            val body = bodyParts.joinToString(" · ").ifBlank { "${r.tripDate} 记得提前做好准备" }

            val openIntent = Intent(applicationContext, MainActivity::class.java).apply {
                flags = Intent.FLAG_ACTIVITY_NEW_TASK or Intent.FLAG_ACTIVITY_CLEAR_TOP
            }
            val pi = PendingIntent.getActivity(
                applicationContext,
                r.tripId.hashCode(),
                openIntent,
                PendingIntent.FLAG_UPDATE_CURRENT or PendingIntent.FLAG_IMMUTABLE
            )

            val notif = NotificationCompat.Builder(applicationContext, CHANNEL_ID)
                .setSmallIcon(android.R.drawable.ic_dialog_info)
                .setContentTitle(title)
                .setContentText(body)
                .setStyle(NotificationCompat.BigTextStyle().bigText(body))
                .setPriority(NotificationCompat.PRIORITY_DEFAULT)
                .setAutoCancel(true)
                .setContentIntent(pi)
                .build()

            runCatching {
                NotificationManagerCompat.from(applicationContext).notify(r.tripId.hashCode(), notif)
                notifiedPrefs.edit().putBoolean(dedupKey, true).apply()
            }
        }
        return Result.success()
    }

    companion object {
        private const val CHANNEL_ID = "familyagent_trips"
        private const val WORK_NAME = "familyagent_trip_reminder_periodic"

        fun schedule(context: Context) {
            val constraints = Constraints.Builder()
                .setRequiredNetworkType(NetworkType.CONNECTED)
                .build()
            val req = PeriodicWorkRequestBuilder<TripReminderWorker>(6, TimeUnit.HOURS)
                .setConstraints(constraints)
                .build()
            WorkManager.getInstance(context).enqueueUniquePeriodicWork(
                WORK_NAME,
                ExistingPeriodicWorkPolicy.KEEP,
                req
            )
        }

        private fun ensureChannel(context: Context) {
            val mgr = context.getSystemService(Context.NOTIFICATION_SERVICE) as NotificationManager
            val ch = NotificationChannel(
                CHANNEL_ID,
                "家庭行程与出行天气提醒",
                NotificationManager.IMPORTANCE_DEFAULT
            ).apply {
                description = "在家庭共享行程前提醒班次与目的地实时天气"
            }
            mgr.createNotificationChannel(ch)
        }
    }
}
