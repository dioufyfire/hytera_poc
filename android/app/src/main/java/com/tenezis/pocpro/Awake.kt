package com.tenezis.pocpro

import android.os.PowerManager
import android.os.SystemClock

/**
 * Garde le processeur éveillé, en continu ou quelques instants. Le reste du temps, la radio dort :
 * un paquet du serveur, une touche ou une alarme la réveille. Utilisable depuis n'importe quel thread.
 */
class Awake(power: PowerManager) {
    private val lock = power.newWakeLock(PowerManager.PARTIAL_WAKE_LOCK, "pocpro:ptt").apply { setReferenceCounted(false) }
    private var kept = false
    private var until = 0L

    /** En continu tant que [on] est vrai. */
    @Synchronized
    fun keep(on: Boolean) {
        if (on == kept) return
        kept = on
        apply()
    }

    /** Au moins [ms] millisecondes à partir de maintenant. */
    @Synchronized
    fun briefly(ms: Long) {
        until = maxOf(until, SystemClock.elapsedRealtime() + ms)
        apply()
    }

    @Synchronized
    fun release() {
        kept = false
        until = 0
        if (lock.isHeld) lock.release()
    }

    private fun apply() {
        val left = until - SystemClock.elapsedRealtime()
        when {
            kept -> lock.acquire()
            left > 0 -> lock.acquire(left) // remplace l'acquisition précédente : pas de compteur
            lock.isHeld -> lock.release()
        }
    }
}
