package com.tenezis.pocpro

import android.content.Context
import android.location.Location
import android.location.LocationListener
import android.location.LocationManager
import android.os.Bundle
import android.os.SystemClock
import android.util.Log
import org.json.JSONObject

/** Suit la position avec le GPS de la radio, à la fréquence demandée. Sur le thread principal. */
class Locator(context: Context, private val onPosition: () -> Unit) {
    private val manager = context.getSystemService(LocationManager::class.java)
    private var interval = 0L
    private var last: Location? = null

    private val listener = object : LocationListener {
        override fun onLocationChanged(location: Location) {
            if (last == null) Log.i(TAG, "premiere position, a ${location.accuracy.toInt()} m pres")
            last = location
            onPosition()
        }

        // Obligatoires avant Android 11. Le GPS rallumé reprend de lui-même.
        override fun onProviderEnabled(provider: String) = Unit
        override fun onProviderDisabled(provider: String) = Unit
        @Deprecated("Obligatoire avant Android 10")
        override fun onStatusChanged(provider: String?, status: Int, extras: Bundle?) = Unit
    }

    /** Demande une position toutes les [ms] millisecondes ; 0 arrête le suivi et oublie la position. */
    fun every(ms: Long) {
        if (ms == interval) return
        manager.removeUpdates(listener)
        interval = 0
        if (ms == 0L) {
            last = null
            return
        }
        try {
            manager.requestLocationUpdates(LocationManager.GPS_PROVIDER, ms, 0f, listener)
            interval = ms
            if (!manager.isProviderEnabled(LocationManager.GPS_PROVIDER)) Log.w(TAG, "GPS desactive sur la radio")
        } catch (e: SecurityException) {
            Log.w(TAG, "position non autorisee") // nouvel essai quand l'app s'ouvre ou se reconnecte
        } catch (e: IllegalArgumentException) {
            Log.w(TAG, "radio sans GPS")
        }
    }

    /** Dernière position au format du protocole. L'âge évite de dépendre de l'heure de la radio. */
    fun position(): JSONObject? = last?.let {
        val age = (SystemClock.elapsedRealtimeNanos() - it.elapsedRealtimeNanos) / 1_000_000_000
        JSONObject().put("lat", it.latitude).put("lon", it.longitude)
            .put("accuracy", it.accuracy.toDouble()).put("age", age.coerceAtLeast(0))
            .apply { if (it.hasSpeed()) put("speed", it.speed * 3.6) } // km/h
    }

    companion object {
        const val NORMAL_MS = 60_000L
        const val SOS_MS = 10_000L
    }
}
