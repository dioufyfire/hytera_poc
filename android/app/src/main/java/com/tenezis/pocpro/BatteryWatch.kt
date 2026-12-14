package com.tenezis.pocpro

import android.content.BroadcastReceiver
import android.content.Context
import android.content.Intent
import android.content.IntentFilter
import android.os.BatteryManager

data class Battery(val level: Int, val charging: Boolean)

/** Suit la batterie. [onChange] n'est appelé que si le pourcentage ou la charge change. */
class BatteryWatch(private val context: Context, private val onChange: () -> Unit) : BroadcastReceiver() {
    var battery: Battery? = null
        private set

    fun start() { context.registerReceiver(this, IntentFilter(Intent.ACTION_BATTERY_CHANGED)) }

    fun stop() = context.unregisterReceiver(this)

    override fun onReceive(context: Context, intent: Intent) {
        val level = intent.getIntExtra(BatteryManager.EXTRA_LEVEL, -1)
        val scale = intent.getIntExtra(BatteryManager.EXTRA_SCALE, -1)
        if (level < 0 || scale <= 0) return
        val now = Battery((level * 100 / scale).coerceIn(0, 100), intent.getIntExtra(BatteryManager.EXTRA_PLUGGED, 0) != 0)
        if (now == battery) return
        battery = now
        onChange()
    }
}
