package com.tenezis.pocpro

import android.os.Handler
import android.os.SystemClock

/**
 * Travailleur isolé : après [intervalMs] sans activité, la radio demande un appui. Sans réponse
 * pendant [ANSWER_MS], l'alarme part comme un SOS. Sur le thread principal.
 */
class LoneWorker(
    private val main: Handler,
    /** La question s'affiche : premier bip. */
    private val ask: () -> Unit,
    /** Bip de rappel, toutes les [REMIND_MS]. */
    private val remind: () -> Unit,
    /** Pas de réponse : déclenche le SOS. */
    private val alarm: () -> Unit,
) {
    /** 0 : pas de suivi. */
    var intervalMs = 0L
        set(value) {
            if (field == value) return
            field = value
            alive()
        }

    var asking = false
        private set

    private var deadline = 0L

    /** Une activité de la personne : PTT, une touche. Renvoie vrai si c'était la réponse attendue. */
    fun alive(): Boolean {
        val answered = asking
        asking = false
        main.removeCallbacks(check)
        main.removeCallbacks(reminder)
        if (intervalMs > 0) main.postDelayed(check, intervalMs)
        return answered
    }

    private val check = Runnable {
        asking = true
        deadline = SystemClock.elapsedRealtime() + ANSWER_MS
        ask()
        main.postDelayed(reminder, REMIND_MS)
    }

    private val reminder = object : Runnable {
        override fun run() {
            if (!asking) return
            if (SystemClock.elapsedRealtime() < deadline) {
                remind()
                main.postDelayed(this, REMIND_MS)
                return
            }
            asking = false
            alarm()
            alive() // la prochaine question viendra après la prise en charge du SOS
        }
    }

    companion object {
        const val ANSWER_MS = 60_000L
        const val REMIND_MS = 10_000L
    }
}
