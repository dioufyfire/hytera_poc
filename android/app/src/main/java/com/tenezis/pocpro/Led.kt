package com.tenezis.pocpro

import android.app.Notification
import android.app.NotificationManager
import android.content.Context
import android.graphics.Color

/**
 * LED de la radio. Android ne la confie aux apps qu'à travers une notification. La PNC360S l'allume même
 * écran allumé, ce que d'autres modèles ne font pas. Pendant la charge, la radio peut imposer sa couleur.
 */
class Led(private val context: Context) {
    /** Durées allumée et éteinte en ms ; éteinte 0 : en continu. */
    enum class Light(val color: Int, val onMs: Int, val offMs: Int) {
        OFF(0, 0, 0),
        OFFLINE(Color.RED, 500, 1500),
        TALK(Color.GREEN, 1, 0),
        MISSED(Color.BLUE, 300, 3000), // messages manqués à écouter
    }

    private val manager = context.getSystemService(NotificationManager::class.java)
    private var shown = Light.OFF

    fun show(light: Light) {
        if (light == shown) return
        shown = light
        manager.cancel(ID)
        if (light == Light.OFF) return
        @Suppress("DEPRECATION") // les canaux de notification n'existent qu'à partir d'Android 8
        val notification = Notification.Builder(context)
            .setSmallIcon(R.drawable.ic_notification)
            .setContentTitle(context.getString(R.string.app_name))
            .setLights(light.color, light.onMs, light.offMs)
            .build()
        manager.notify(ID, notification)
    }

    companion object {
        private const val ID = 2 // 1 : notification du service

        fun lightFor(state: PttState) = when {
            state.connection == Connection.NOT_CONFIGURED -> Light.OFF
            state.connection != Connection.CONNECTED -> Light.OFFLINE
            state.speaker != null || state.talk == Talk.TALKING || state.replaying != null -> Light.TALK
            state.missed > 0 -> Light.MISSED
            else -> Light.OFF
        }
    }
}
