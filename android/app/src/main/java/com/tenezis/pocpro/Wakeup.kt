package com.tenezis.pocpro

import android.app.AlarmManager
import android.app.PendingIntent
import android.content.BroadcastReceiver
import android.content.Context
import android.content.Intent
import android.content.IntentFilter
import android.os.SystemClock

/**
 * Réveil programmé, qui sonne même quand la radio dort ou est en veille profonde (Doze), contrairement
 * aux délais d'un Handler, suspendus pendant le sommeil. [onAlarm] est appelé sur le thread principal,
 * processeur éveillé.
 */
class Wakeup(private val context: Context, name: String, private val onAlarm: () -> Unit) : BroadcastReceiver() {
    private val action = "com.tenezis.pocpro.ALARME.$name"
    private val manager = context.getSystemService(AlarmManager::class.java)
    private val intent = PendingIntent.getBroadcast(
        context, 0, Intent(action).setPackage(context.packageName), PendingIntent.FLAG_IMMUTABLE,
    )

    init {
        context.registerReceiver(this, IntentFilter(action), PERMISSION, null)
    }

    /** Sonne dans [ms] millisecondes, en remplaçant le réveil prévu ; 0 l'annule. */
    fun inMs(ms: Long) {
        if (ms <= 0) return manager.cancel(intent)
        // Sans limite de fréquence en veille profonde pour une app exemptée d'optimisation de batterie.
        manager.setExactAndAllowWhileIdle(AlarmManager.ELAPSED_REALTIME_WAKEUP, SystemClock.elapsedRealtime() + ms, intent)
    }

    fun close() {
        manager.cancel(intent)
        context.unregisterReceiver(this)
    }

    override fun onReceive(context: Context, intent: Intent) = onAlarm()

    private companion object {
        /** Réservée à l'app : une autre ne peut pas déclencher nos réveils. */
        const val PERMISSION = "com.tenezis.pocpro.ALARME"
    }
}
