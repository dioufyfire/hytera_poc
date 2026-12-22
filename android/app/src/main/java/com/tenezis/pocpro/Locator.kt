package com.tenezis.pocpro

import android.content.Context
import android.location.Location
import android.location.LocationListener
import android.location.LocationManager
import android.os.Bundle
import android.os.SystemClock
import android.util.Log
import org.json.JSONObject

/**
 * Suit la position avec le GPS de la radio, à la fréquence demandée. Sur le thread principal.
 *
 * Le GPS est la deuxième dépense de la radio après le processeur : à l'intérieur, il cherche les
 * satellites sans fin. Hors SOS, il ne s'allume donc que le temps d'une position, puis s'éteint jusqu'à
 * la suivante. Sans position au bout de [SEARCH_MS], il se repose [REST_MS] avant de réessayer.
 * En SOS, il reste allumé.
 *
 * [onFix] reçoit chaque bonne position hors SOS, [onNoFix] est appelé quand le GPS n'en trouve pas.
 */
class Locator(
    context: Context,
    private val onPosition: () -> Unit,
    private val onFix: (Location) -> Unit,
    private val onNoFix: () -> Unit,
) {
    private val manager = context.getSystemService(LocationManager::class.java)
    private val alarm = Wakeup(context, "gps", ::step)
    private var interval = 0L
    private var listening = false
    private var searchStart = 0L // 0 : pas de recherche en cours (mode économe)
    private var last: Location? = null

    private val listener = object : LocationListener {
        override fun onLocationChanged(location: Location) {
            if (last == null) Log.i(TAG, "premiere position, a ${location.accuracy.toInt()} m pres")
            last = location
            onPosition()
            if (searchStart > 0 && location.accuracy <= GOOD_M) {
                val took = SystemClock.elapsedRealtime() - searchStart
                stopListening()
                searchStart = 0
                alarm.inMs((interval - took).coerceAtLeast(MIN_PAUSE_MS))
                onFix(location)
            }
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
        stopListening()
        alarm.inMs(0)
        searchStart = 0
        interval = ms
        when {
            ms == 0L -> last = null
            ms <= CONTINUOUS_MS -> if (listen(ms)) alarm.inMs(SOS_WAIT_MS) // SOS : chaque seconde compte
            else -> step()
        }
    }

    /** Début d'une recherche, ou fin d'une recherche sans résultat. */
    private fun step() {
        if (interval == 0L) return
        if (interval <= CONTINUOUS_MS) { // SOS : le GPS continue de chercher
            alarm.inMs(SOS_AGAIN_MS)
            val at = (last?.elapsedRealtimeNanos ?: 0) / 1_000_000
            if (last == null || SystemClock.elapsedRealtime() - at > CONTINUOUS_MS) onNoFix()
            return
        }
        if (searchStart > 0) {
            stopListening()
            val found = (last?.elapsedRealtimeNanos ?: 0) / 1_000_000 >= searchStart // même imprécise
            if (found) {
                alarm.inMs((interval - SEARCH_MS).coerceAtLeast(MIN_PAUSE_MS))
            } else {
                Log.i(TAG, "pas de position GPS, nouvel essai dans ${REST_MS / 60_000} min")
                alarm.inMs(REST_MS)
            }
            searchStart = 0
            if (!found) onNoFix()
            return
        }
        if (!listen(FAST_MS)) return
        searchStart = SystemClock.elapsedRealtime()
        alarm.inMs(SEARCH_MS)
    }

    private fun listen(ms: Long): Boolean {
        try {
            manager.requestLocationUpdates(LocationManager.GPS_PROVIDER, ms, 0f, listener)
            listening = true
            if (!manager.isProviderEnabled(LocationManager.GPS_PROVIDER)) Log.w(TAG, "GPS desactive sur la radio")
        } catch (e: SecurityException) {
            Log.w(TAG, "position non autorisee") // nouvel essai quand l'app s'ouvre ou se reconnecte
            interval = 0
        } catch (e: IllegalArgumentException) {
            Log.w(TAG, "radio sans GPS")
            interval = 0
        }
        return listening
    }

    private fun stopListening() {
        if (listening) manager.removeUpdates(listener)
        listening = false
    }

    fun close() {
        every(0)
        alarm.close()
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
        private const val CONTINUOUS_MS = 30_000L // en dessous, le GPS reste allumé
        private const val FAST_MS = 1000L // pendant une recherche
        private const val SEARCH_MS = 45_000L
        private const val SOS_WAIT_MS = 20_000L // sans GPS après ce délai, en SOS : chercher autrement
        private const val SOS_AGAIN_MS = 60_000L
        private const val REST_MS = 5 * 60_000L
        private const val MIN_PAUSE_MS = 10_000L
        private const val GOOD_M = 50f
    }
}
