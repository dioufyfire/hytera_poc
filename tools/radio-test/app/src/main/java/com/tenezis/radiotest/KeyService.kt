package com.tenezis.radiotest

import android.app.Notification
import android.app.Service
import android.content.BroadcastReceiver
import android.content.Context
import android.content.Intent
import android.content.IntentFilter
import android.os.IBinder
import android.os.PowerManager
import android.view.KeyEvent

/**
 * Service au premier plan : vérifie que PTT et SOS arrivent même app fermée ou écran éteint.
 * PTT tenu = enregistrement, PTT relâché = réécoute.
 */
class KeyService : Service() {
    private val voice = VoiceLoop(Journal::add)

    private val receiver = object : BroadcastReceiver() {
        override fun onReceive(context: Context, intent: Intent) {
            val code = intent.getIntExtra("keycode", -1)
            val down = intent.getIntExtra("action", -1) == KeyEvent.ACTION_DOWN
            val name = when (code) {
                HardwareKeys.PTT -> "PTT"
                HardwareKeys.SOS -> "SOS"
                else -> "code $code"
            }
            val screenOn = getSystemService(PowerManager::class.java).isInteractive
            Journal.add("$name ${if (down) "appui" else "relache"} ecran=${if (screenOn) "on" else "off"}")
            if (code == HardwareKeys.PTT) {
                if (down) voice.startRecording() else voice.playBack()
            }
        }
    }

    @Suppress("DEPRECATION") // les canaux de notification n'existent qu'à partir d'Android 8
    override fun onCreate() {
        super.onCreate()
        val notification = Notification.Builder(this)
            .setSmallIcon(android.R.drawable.ic_btn_speak_now)
            .setContentTitle("Radio Test")
            .build()
        startForeground(1, notification)
        registerReceiver(receiver, IntentFilter(HardwareKeys.ACTION_KEY))
        Journal.add("Service pret")
    }

    override fun onStartCommand(intent: Intent?, flags: Int, startId: Int) = START_STICKY

    override fun onDestroy() {
        unregisterReceiver(receiver)
        voice.stop()
        super.onDestroy()
    }

    override fun onBind(intent: Intent?): IBinder? = null
}
