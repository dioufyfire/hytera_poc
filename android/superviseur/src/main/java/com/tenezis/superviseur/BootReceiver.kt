package com.tenezis.superviseur

import android.content.BroadcastReceiver
import android.content.Context
import android.content.Intent

/** Après un redémarrage du téléphone, la veille des SOS reprend sans ouvrir l'app. */
class BootReceiver : BroadcastReceiver() {
    override fun onReceive(context: Context, intent: Intent) {
        if (intent.action == Intent.ACTION_BOOT_COMPLETED && Server.get(context) != null) WatchService.start(context)
    }
}
