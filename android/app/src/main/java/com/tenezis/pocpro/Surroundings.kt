package com.tenezis.pocpro

import android.content.BroadcastReceiver
import android.content.Context
import android.content.Intent
import android.content.IntentFilter
import android.net.ConnectivityManager
import android.net.wifi.WifiManager
import android.os.Handler
import android.os.SystemClock
import android.telephony.CellInfoGsm
import android.telephony.CellInfoLte
import android.telephony.CellInfoWcdma
import android.telephony.TelephonyManager
import android.telephony.gsm.GsmCellLocation
import android.util.Log
import org.json.JSONArray
import org.json.JSONObject

data class SeenWifi(val mac: String, val dbm: Int)

data class SeenCell(val radio: String, val mcc: Int, val mnc: Int, val lac: Int, val cid: Int, val dbm: Int) {
    /** Android donne la valeur maximale pour ce qu'il ne connaît pas, surtout pour les antennes voisines. */
    val known get() = mcc in 1..999 && mnc in 0..999 && lac in 0..0xffff && cid in 1..0xfffffff
}

/** Ce que la radio captait à [takenAt] (elapsedRealtime), avec la position GPS si elle était connue. */
class Scan(val wifi: List<SeenWifi>, val cells: List<SeenCell>, val takenAt: Long, val position: JSONObject?) {
    /** Au format du protocole, sans dépasser la taille admise par le serveur. */
    fun json(now: Long): JSONObject {
        val json = JSONObject().put("age", (now - takenAt).coerceAtLeast(0) / 1000)
        json.put("wifi", JSONArray(wifi.sortedByDescending { it.dbm }.take(MAX_WIFI).map {
            JSONObject().put("mac", it.mac).put("dbm", it.dbm)
        }))
        json.put("cells", JSONArray(cells.filter { it.known }.take(MAX_CELLS).map {
            JSONObject().put("radio", it.radio).put("mcc", it.mcc).put("mnc", it.mnc).put("lac", it.lac)
                .put("cid", it.cid).put("dbm", it.dbm)
        }))
        if (position != null) json.put("position", position)
        return json
    }

    companion object {
        const val MAX_WIFI = 15
        const val MAX_CELLS = 7
    }
}

/**
 * Relève les Wi-Fi et les antennes captés, pour que le serveur situe la radio quand le GPS échoue.
 * Rien n'est relevé en continu : une recherche Wi-Fi dure quelques secondes. Sur le thread principal.
 */
class Surroundings(private val context: Context, private val main: Handler) {
    private val wifi = context.applicationContext.getSystemService(Context.WIFI_SERVICE) as WifiManager
    private val phone = context.getSystemService(TelephonyManager::class.java)
    private var finish: Runnable? = null // recherche en cours

    private val results = object : BroadcastReceiver() {
        override fun onReceive(context: Context, intent: Intent) {
            finish?.run()
        }
    }

    /** Appelle [done] au plus tard après [WAIT_MS]. Sans effet si un relevé est déjà en cours. */
    fun scan(position: JSONObject?, done: (Scan) -> Unit) {
        if (finish != null) return
        val end = Runnable {
            stop()
            val scan = Scan(nearbyWifi(), nearbyCells(), SystemClock.elapsedRealtime(), position)
            Log.i(TAG, "releve : ${scan.wifi.size} Wi-Fi, ${scan.cells.count { it.known }} antenne(s)")
            done(scan)
        }
        finish = end
        context.registerReceiver(results, IntentFilter(WifiManager.SCAN_RESULTS_AVAILABLE_ACTION))
        // Marche aussi Wi-Fi éteint, si la recherche permanente est permise : voir provision.sh.
        @Suppress("DEPRECATION")
        val started = (wifi.isWifiEnabled || wifi.isScanAlwaysAvailable) && wifi.startScan()
        main.postDelayed(end, if (started) WAIT_MS else 0)
    }

    private fun stop() {
        val end = finish ?: return
        finish = null
        main.removeCallbacks(end)
        context.unregisterReceiver(results)
    }

    fun close() = stop()

    private fun nearbyWifi(): List<SeenWifi> = try {
        val oldest = SystemClock.elapsedRealtime() - FRESH_MS
        wifi.scanResults.orEmpty()
            .filter { it.timestamp / 1000 >= oldest && it.BSSID != null }
            .filterNot { it.SSID.orEmpty().endsWith("_nomap") } // son propriétaire refuse d'aider à localiser
            .map { SeenWifi(it.BSSID, it.level) }
    } catch (e: SecurityException) {
        Log.w(TAG, "Wi-Fi non autorises")
        emptyList()
    }

    /** L'antenne utilisée d'abord, puis ses voisines. */
    @Suppress("DEPRECATION") // les remplaçants demandent Android 9 ou plus
    private fun nearbyCells(): List<SeenCell> = try {
        val found = phone.allCellInfo.orEmpty().sortedByDescending { it.isRegistered }.mapNotNull {
            when (it) {
                is CellInfoLte -> it.cellIdentity.run { SeenCell("lte", mcc, mnc, tac, ci, it.cellSignalStrength.dbm) }
                is CellInfoWcdma -> it.cellIdentity.run { SeenCell("umts", mcc, mnc, lac, cid, it.cellSignalStrength.dbm) }
                is CellInfoGsm -> it.cellIdentity.run { SeenCell("gsm", mcc, mnc, lac, cid, it.cellSignalStrength.dbm) }
                else -> null
            }
        }
        if (found.any { it.known }) found else listOfNotNull(currentCell())
    } catch (e: SecurityException) {
        Log.w(TAG, "antennes non autorisees")
        emptyList()
    }

    /** Pour les radios dont le modem ne remplit pas la liste des antennes. */
    @Suppress("DEPRECATION")
    private fun currentCell(): SeenCell? {
        val cell = try {
            phone.cellLocation as? GsmCellLocation
        } catch (e: SecurityException) {
            null
        } ?: return null
        val operator = phone.networkOperator.orEmpty()
        if (operator.length < 5) return null
        // TelephonyManager.networkType demanderait une autorisation de plus (READ_PHONE_STATE).
        val mobile = context.getSystemService(ConnectivityManager::class.java).getNetworkInfo(ConnectivityManager.TYPE_MOBILE)
        val radio = when (mobile?.subtype ?: TelephonyManager.NETWORK_TYPE_UNKNOWN) {
            TelephonyManager.NETWORK_TYPE_LTE -> "lte"
            TelephonyManager.NETWORK_TYPE_GPRS, TelephonyManager.NETWORK_TYPE_EDGE, TelephonyManager.NETWORK_TYPE_GSM -> "gsm"
            TelephonyManager.NETWORK_TYPE_UNKNOWN -> return null
            else -> "umts"
        }
        return SeenCell(radio, operator.take(3).toIntOrNull() ?: 0, operator.drop(3).toIntOrNull() ?: 0, cell.lac, cell.cid, 0)
    }

    companion object {
        const val WAIT_MS = 8000L
        private const val FRESH_MS = 60_000L
    }
}
