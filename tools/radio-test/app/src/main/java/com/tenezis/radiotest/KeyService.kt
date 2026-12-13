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
 * Sans serveur : PTT tenu = enregistrement, PTT relâché = réécoute.
 * Avec un serveur (extra "host") : PTT tenu = parole dans le groupe 1.
 */
class KeyService : Service() {
    private val voice = VoiceLoop(Journal::add)
    private var client: VoiceClient? = null

    private val receiver = object : BroadcastReceiver() {
        override fun onReceive(context: Context, intent: Intent) {
            if (intent.action == HardwareKeys.ACTION_PTT_RELEASE) {
                client?.stopTalking() // plus rapide, ACTION_KEY suit et sert de secours
                return
            }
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
                val c = client
                if (c != null) {
                    if (down) c.talk() else c.stopTalking()
                } else {
                    if (down) voice.startRecording() else voice.playBack()
                }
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
        val filter = IntentFilter(HardwareKeys.ACTION_KEY)
        filter.addAction(HardwareKeys.ACTION_PTT_RELEASE)
        registerReceiver(receiver, filter)
        Journal.add("Service pret")
    }

    override fun onStartCommand(intent: Intent?, flags: Int, startId: Int): Int {
        intent?.getStringExtra("host")?.let { host ->
            client?.close()
            client = VoiceClient(this, host, talkGroup = 1, listenGroup = 1, log = Journal::add)
        }
        return START_STICKY
    }

    override fun onDestroy() {
        unregisterReceiver(receiver)
        voice.stop()
        client?.close()
        super.onDestroy()
    }

    override fun onBind(intent: Intent?): IBinder? = null
}
