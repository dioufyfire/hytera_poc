package com.tenezis.pocpro

import java.util.concurrent.atomic.AtomicInteger

/** Message de groupe entendu en partie ou pas du tout, à rejouer depuis l'enregistrement du serveur. */
class MissedMessage(val talk: Long, val label: String, val at: Long, val audio: Boolean)

/**
 * Repère les messages manqués pendant une coupure réseau, sans rien changer à la voix en direct.
 *
 * Le serveur numérote chaque prise de parole (`floor_taken`) et dit combien de trames il a relayées à la fin
 * (`floor_idle`). Si la radio en a reçu moins de [MIN_RECEIVED_PERCENT] %, le message est manqué. Après une
 * reconnexion, la radio demande ce qui a suivi le dernier message entendu en entier : le serveur répond avec
 * les plus récents (`missed`).
 *
 * Appelé sur le thread principal, sauf [frame] qui vient du thread de réception.
 *
 * @param now horloge en ms, qui ne recule pas (elapsedRealtime) ; l'heure de la radio peut être fausse.
 */
class MissedTracker(private val now: () -> Long) {
    /** Dernier message du groupe entendu en entier, 0 : aucun depuis l'arrivée dans le groupe. */
    var lastHeard = 0L
        private set
    private var group = 0
    private var current = 0L // prise de parole en cours d'écoute
    private var currentLabel = ""
    @Volatile private var currentGroup = 0
    private val received = AtomicInteger()
    private val missed = ArrayList<MissedMessage>() // du plus ancien au plus récent
    private val heard = ArrayDeque<Long>() // derniers entendus en entier, pour ne pas les reproposer

    /** Messages manqués encore utiles, du plus ancien au plus récent. */
    val messages: List<MissedMessage>
        get() {
            val limit = now() - MAX_AGE_MS
            missed.removeAll { it.at < limit }
            return missed.toList()
        }

    /** Reprend le repère gardé avant un redémarrage de l'app ou de la radio. */
    fun restore(group: Int, lastHeard: Long) {
        this.group = group
        this.lastHeard = lastHeard
    }

    /** La radio écoute ce groupe. Un autre groupe repart de zéro : ses numéros ne suivent pas les nôtres. */
    fun joined(group: Int) {
        if (group == this.group) return
        this.group = group
        lastHeard = 0
        heard.clear()
        current = 0
        currentGroup = 0
    }

    fun taken(talk: Long, group: Int, label: String) {
        if (talk == 0L || group != this.group) return
        current = talk
        currentLabel = label
        received.set(0)
        currentGroup = group
    }

    /** Une trame reçue en direct. */
    fun frame(group: Int) {
        if (group != 0 && group == currentGroup) received.incrementAndGet()
    }

    /** Fin d'une prise de parole. Renvoie vrai si elle vient d'être manquée. */
    fun idle(talk: Long, frames: Int): Boolean {
        if (talk == 0L || talk != current) return false // début non vu : arrivé au milieu
        current = 0
        currentGroup = 0
        if (frames > 0 && received.get() * 100 < frames * MIN_RECEIVED_PERCENT) {
            return add(MissedMessage(talk, currentLabel, now(), audio = true))
        }
        lastHeard = maxOf(lastHeard, talk)
        heard.addLast(talk)
        if (heard.size > MAX_MESSAGES * 2) heard.removeFirst()
        return false
    }

    /** Réponse du serveur à `missed` : renvoie vrai si un message s'ajoute. */
    fun fromServer(found: List<MissedMessage>): Boolean {
        var added = false
        for (m in found) {
            if (m.talk !in heard) added = add(m) || added
        }
        return added
    }

    /** Rejoué en entier, ou abandonné. */
    fun done(talk: Long) {
        missed.removeAll { it.talk == talk }
    }

    private fun add(m: MissedMessage): Boolean {
        if (missed.any { it.talk == m.talk }) return false
        missed += m
        missed.sortBy { it.talk }
        while (missed.size > MAX_MESSAGES) missed.removeAt(0)
        return missed.any { it.talk == m.talk }
    }

    companion object {
        const val MAX_MESSAGES = 5
        const val MAX_AGE_MS = 10 * 60_000L
        const val MIN_RECEIVED_PERCENT = 70
    }
}
