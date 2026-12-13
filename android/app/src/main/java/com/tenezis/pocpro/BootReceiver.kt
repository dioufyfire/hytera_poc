package com.tenezis.pocpro

import android.content.BroadcastReceiver
import android.content.Context
import android.content.Intent

/** Démarre le service à l'allumage de la radio et après une mise à jour de l'app. */
class BootReceiver : BroadcastReceiver() {
    override fun onReceive(context: Context, intent: Intent) {
        if (intent.action == Intent.ACTION_BOOT_COMPLETED || intent.action == Intent.ACTION_MY_PACKAGE_REPLACED) {
            PttService.start(context)
        }
    }
}
