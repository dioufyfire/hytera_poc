package com.tenezis.pocpro

import android.content.Context
import android.util.Log
import org.json.JSONException
import org.json.JSONObject
import java.io.File
import java.io.IOException

/** Réglages propres à la radio, déposés par le script provision.sh. */
class Config(
    val url: String, // wss://hôte/v1/radio
    val device: String,
    val token: String,
    val ca: String?, // certificat du serveur de test, en PEM ; null = autorités habituelles
) {
    companion object {
        private const val FILE = "config.json"

        /**
         * Lit la configuration. Un fichier déposé par ADB dans le dossier externe de l'app est
         * d'abord déplacé dans son dossier privé, illisible pour les autres apps.
         */
        fun load(context: Context): Config? {
            val private = File(context.filesDir, FILE)
            val dropped = dropped(context)
            try {
                if (dropped != null && dropped.exists()) {
                    val text = dropped.readText()
                    parse(text) // un fichier invalide ne remplace pas le bon
                    private.writeText(text)
                    dropped.delete()
                }
            } catch (e: IOException) {
                Log.e(TAG, "configuration illisible", e)
            } catch (e: JSONException) {
                Log.e(TAG, "configuration invalide : ${e.message}")
            }
            return try {
                if (private.exists()) parse(private.readText()) else null
            } catch (e: JSONException) {
                Log.e(TAG, "configuration invalide : ${e.message}")
                null
            }
        }

        /** Vrai si une nouvelle configuration a été déposée par ADB. */
        fun isWaiting(context: Context) = dropped(context)?.exists() == true

        private fun dropped(context: Context) = context.getExternalFilesDir(null)?.let { File(it, FILE) }

        fun parse(text: String): Config {
            val json = JSONObject(text)
            val url = json.getString("url")
            if (!url.startsWith("wss://")) throw JSONException("url doit commencer par wss://")
            return Config(url, json.getString("device"), json.getString("token"), json.optString("ca").ifEmpty { null })
        }
    }
}
