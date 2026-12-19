package com.tenezis.superviseur

import android.content.Context

/** Adresse du serveur, saisie une fois au premier lancement. */
object Server {
    private const val PREFS = "superviseur"

    fun get(context: Context): String? =
        context.getSharedPreferences(PREFS, Context.MODE_PRIVATE).getString("server", null)

    fun set(context: Context, url: String?) {
        context.getSharedPreferences(PREFS, Context.MODE_PRIVATE).edit().putString("server", url).apply()
    }

    /** Écoute des groupes gardée hors de l'écran : choisie dans la console, désactivée par défaut. */
    fun background(context: Context): Boolean =
        context.getSharedPreferences(PREFS, Context.MODE_PRIVATE).getBoolean("background", false)

    fun setBackground(context: Context, on: Boolean) {
        context.getSharedPreferences(PREFS, Context.MODE_PRIVATE).edit().putBoolean("background", on).apply()
    }

    /**
     * Serveur d'essai sur l'ordinateur du développeur (10.0.2.2 depuis l'émulateur) : son certificat de
     * développement est accepté. Partout ailleurs, seul un vrai certificat passe.
     */
    fun local(url: String): Boolean = runCatching { java.net.URI(url).host }.getOrNull() in setOf("10.0.2.2", "127.0.0.1", "localhost")

    /** « pocpro.tenezis.pro » devient « https://pocpro.tenezis.pro » ; null si l'adresse n'a pas de sens. */
    fun clean(text: String): String? {
        var t = text.trim().trimEnd('/')
        if (t.isEmpty() || t.contains(' ')) return null
        if (!t.startsWith("https://") && !t.startsWith("http://")) t = "https://$t"
        return runCatching { java.net.URI(t) }.getOrNull()?.takeIf { it.host != null }?.let { t }
    }
}
