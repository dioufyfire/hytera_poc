package com.tenezis.pocpro

import android.app.admin.DeviceAdminReceiver
import android.app.admin.DevicePolicyManager
import android.content.BroadcastReceiver
import android.content.ComponentName
import android.content.Context
import android.content.Intent
import android.util.Log

/**
 * Rend l'app « propriétaire de l'appareil », ce qui lui permet d'installer ses mises à jour sans
 * confirmation. Activé une fois par USB : adb shell dpm set-device-owner com.tenezis.pocpro/.Owner
 */
class Owner : DeviceAdminReceiver()

/**
 * Rend ce rôle, par exemple avant de désinstaller l'app, qu'Android refuse sinon :
 * adb shell am broadcast -a com.tenezis.pocpro.RENDRE_LA_RADIO -n com.tenezis.pocpro/.OwnerRelease
 * Réservé à ADB : seul le shell a la permission DUMP exigée par le manifeste.
 */
class OwnerRelease : BroadcastReceiver() {
    override fun onReceive(context: Context, intent: Intent) {
        val policy = context.getSystemService(DevicePolicyManager::class.java)
        if (!policy.isDeviceOwnerApp(context.packageName)) return
        policy.clearDeviceOwnerApp(context.packageName)
        policy.removeActiveAdmin(ComponentName(context, Owner::class.java))
        Log.i(TAG, "role de proprietaire rendu")
    }
}
