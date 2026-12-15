package com.tenezis.pocpro

import android.content.SharedPreferences
import org.json.JSONObject
import java.util.UUID

/** Où en est notre propre SOS. */
enum class SosState { NONE, SENDING, RECEIVED }

class Alarm(val id: Int, val label: String)

/**
 * Notre SOS. Sa clé est enregistrée sur la radio : il est renvoyé jusqu'à la réponse du serveur, même
 * après une coupure du réseau ou un redémarrage, et le serveur ne le compte qu'une fois.
 */
class Sos(private val preferences: SharedPreferences) {
    /** Clé du SOS en cours, null sinon. */
    var key: String? = preferences.getString(KEY, null)
        private set(value) {
            field = value
            preferences.edit().putString(KEY, value).commit() // sur le disque avant de continuer
        }

    /** Raison envoyée avec le SOS : lone_worker, ou vide pour un appui sur la touche. */
    var reason: String = preferences.getString(REASON, "") ?: ""
        private set

    /** Déclenche un SOS. Renvoie faux s'il y en a déjà un. */
    fun raise(reason: String = ""): Boolean {
        if (key != null) return false
        this.reason = reason
        preferences.edit().putString(REASON, reason).commit()
        key = UUID.randomUUID().toString()
        return true
    }

    /** Vrai si ce message concerne notre SOS. */
    fun isOurs(message: JSONObject) = key != null && message.optString("key") == key

    fun clear() {
        key = null
    }

    companion object {
        private const val KEY = "sos"
        private const val REASON = "sos-raison"
        const val LONE_WORKER = "lone_worker"
        const val HOLD_MS = 1500L // appui long, contre les déclenchements accidentels
        const val RESEND_MS = 3000L
    }
}
