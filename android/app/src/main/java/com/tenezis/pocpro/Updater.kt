package com.tenezis.pocpro

import android.app.PendingIntent
import android.app.admin.DevicePolicyManager
import android.content.BroadcastReceiver
import android.content.Context
import android.content.Intent
import android.content.IntentFilter
import android.content.pm.PackageInstaller
import android.os.Handler
import android.os.PowerManager
import android.os.Looper
import android.util.Log
import okhttp3.OkHttpClient
import okhttp3.Request
import org.json.JSONObject
import java.io.File
import java.io.FileOutputStream
import java.io.IOException
import java.security.MessageDigest
import kotlin.concurrent.thread

/**
 * Installe la version de l'application proposée par le serveur : téléchargement repris là où il s'est
 * arrêté, contrôle de l'empreinte, puis installation quand la radio ne sert pas.
 *
 * Sans confirmation seulement si l'app est « propriétaire de l'appareil » (provision.sh s'en charge) ;
 * sinon Android montre sa fenêtre d'installation, à valider avec les touches. Android refuse de lui-même
 * un APK qui ne serait pas signé par la même clé que l'app installée.
 */
class Updater(
    private val context: Context,
    private val client: OkHttpClient,
    val config: Config,
    /** Signale l'avancement au serveur : download, install, confirm ou failed. */
    private val report: (state: String, reason: String?) -> Unit,
    /** Vrai pendant une communication ou un SOS : l'installation attend. */
    private val busy: () -> Boolean,
) {
    private class Offer(val version: Int, val name: String, val size: Long, val sha256: String)

    private val main = Handler(Looper.getMainLooper())
    private val preferences = context.getSharedPreferences("mise-a-jour", Context.MODE_PRIVATE)
    private var working: Int = 0 // version en cours de téléchargement ou d'installation
    private var ready: File? = null

    /** Appelée sur le thread principal avec le champ « update » du serveur. */
    fun offer(json: JSONObject) {
        val offer = Offer(json.getInt("version"), json.optString("name"), json.getLong("size"), json.getString("sha256"))
        if (offer.version <= installedVersion(context)) return
        if (offer.version == working) { // proposée de nouveau : une confirmation a pu être ignorée
            if (ready != null) installWhenIdle(offer)
            return
        }
        if (preferences.getInt(failuresKey(offer.sha256), 0) >= MAX_FAILURES) {
            Log.w(TAG, "version ${offer.name} abandonnee apres $MAX_FAILURES echecs")
            return
        }
        working = offer.version
        ready = null
        Log.i(TAG, "mise a jour proposee : ${offer.name}")
        report("download", null)
        thread(name = "mise-a-jour") {
            // La radio dort au repos : sans ce verrou, le téléchargement s'arrêterait avec elle.
            val awake = context.getSystemService(PowerManager::class.java)
                .newWakeLock(PowerManager.PARTIAL_WAKE_LOCK, "pocpro:mise-a-jour")
            awake.acquire(DOWNLOAD_MS)
            val file = try {
                download(offer)
            } catch (e: IOException) {
                Log.w(TAG, "telechargement interrompu : $e")
                main.post { if (working == offer.version) working = 0 } // repris à la prochaine proposition
                report("failed", "téléchargement interrompu : ${e.message}")
                return@thread
            } finally {
                if (awake.isHeld) awake.release()
            }
            main.post {
                if (working != offer.version) return@post
                if (file == null) {
                    failed(offer, "fichier reçu différent de la version publiée")
                    return@post
                }
                ready = file
                installWhenIdle(offer)
            }
        }
    }

    private fun download(offer: Offer): File? {
        val dir = File(context.cacheDir, "mise-a-jour").apply { mkdirs() }
        // Nommé par son empreinte : une version republiée avec le même numéro repart de zéro.
        val name = "${offer.sha256.take(16)}.apk"
        dir.listFiles()?.filter { it.name != name }?.forEach { it.delete() }
        val file = File(dir, name)
        if (file.length() > offer.size) file.delete()
        if (file.length() < offer.size) {
            val url = config.url.replaceFirst("wss://", "https://").substringBefore("/v1/") + "/v1/app?version=${offer.version}"
            val request = Request.Builder().url(url)
                .header("X-Device", config.device).header("Authorization", "Bearer ${config.token}")
                .apply { if (file.length() > 0) header("Range", "bytes=${file.length()}-") }
                .build()
            client.newCall(request).execute().use { response ->
                val append = response.code == 206
                if (!response.isSuccessful) throw IOException("réponse ${response.code}")
                FileOutputStream(file, append).use { out -> response.body!!.byteStream().copyTo(out) }
            }
        }
        val digest = MessageDigest.getInstance("SHA-256")
        file.inputStream().use { input ->
            val buffer = ByteArray(64 * 1024)
            while (true) {
                val n = input.read(buffer)
                if (n < 0) break
                digest.update(buffer, 0, n)
            }
        }
        val sum = digest.digest().joinToString("") { "%02x".format(it) }
        if (file.length() != offer.size || sum != offer.sha256) {
            file.delete()
            return null
        }
        return file
    }

    private fun installWhenIdle(offer: Offer) {
        if (working != offer.version) return
        if (busy()) {
            main.postDelayed({ installWhenIdle(offer) }, IDLE_CHECK_MS)
            return
        }
        val file = ready ?: return
        Log.i(TAG, "installation de ${offer.name}")
        report("install", null)
        try {
            install(file, offer)
        } catch (e: IOException) {
            failed(offer, "installation impossible : ${e.message}")
        } catch (e: SecurityException) {
            failed(offer, "installation refusée : ${e.message}")
        }
    }

    private fun install(file: File, offer: Offer) {
        val installer = context.packageManager.packageInstaller
        val params = PackageInstaller.SessionParams(PackageInstaller.SessionParams.MODE_FULL_INSTALL)
        params.setAppPackageName(context.packageName)
        val id = installer.createSession(params)
        installer.openSession(id).use { session ->
            session.openWrite("pocpro.apk", 0, file.length()).use { out ->
                file.inputStream().use { it.copyTo(out) }
                session.fsync(out)
            }
            val action = "${context.packageName}.INSTALLE"
            context.applicationContext.registerReceiver(Result(offer), IntentFilter(action))
            val intent = PendingIntent.getBroadcast(context, offer.version, Intent(action).setPackage(context.packageName), PendingIntent.FLAG_UPDATE_CURRENT)
            session.commit(intent.intentSender)
        }
    }

    /** Réponse d'Android. En cas de succès, l'app est arrêtée puis relancée par BootReceiver. */
    private inner class Result(private val offer: Offer) : BroadcastReceiver() {
        override fun onReceive(context: Context, intent: Intent) {
            when (val status = intent.getIntExtra(PackageInstaller.EXTRA_STATUS, PackageInstaller.STATUS_FAILURE)) {
                PackageInstaller.STATUS_PENDING_USER_ACTION -> {
                    Log.i(TAG, "installation a confirmer sur la radio")
                    report("confirm", null)
                    @Suppress("DEPRECATION")
                    val confirm = intent.getParcelableExtra<Intent>(Intent.EXTRA_INTENT)
                    confirm?.addFlags(Intent.FLAG_ACTIVITY_NEW_TASK)?.let(context::startActivity)
                }
                PackageInstaller.STATUS_SUCCESS -> Log.i(TAG, "installation reussie")
                else -> {
                    context.unregisterReceiver(this)
                    val message = intent.getStringExtra(PackageInstaller.EXTRA_STATUS_MESSAGE) ?: "erreur $status"
                    failed(offer, message)
                }
            }
        }
    }

    private fun failed(offer: Offer, reason: String) {
        Log.w(TAG, "mise a jour refusee : $reason")
        val key = failuresKey(offer.sha256)
        preferences.edit().putInt(key, preferences.getInt(key, 0) + 1).apply()
        if (working == offer.version) working = 0
        report("failed", reason)
    }

    companion object {
        private const val IDLE_CHECK_MS = 15_000L
        private const val DOWNLOAD_MS = 10 * 60_000L
        private const val MAX_FAILURES = 3
        private fun failuresKey(sha256: String) = "echecs-${sha256.take(16)}"

        fun installedVersion(context: Context): Int {
            @Suppress("DEPRECATION")
            return context.packageManager.getPackageInfo(context.packageName, 0).versionCode
        }

        fun installedName(context: Context): String =
            context.packageManager.getPackageInfo(context.packageName, 0).versionName ?: ""

        fun isOwner(context: Context) =
            context.getSystemService(DevicePolicyManager::class.java).isDeviceOwnerApp(context.packageName)
    }
}
