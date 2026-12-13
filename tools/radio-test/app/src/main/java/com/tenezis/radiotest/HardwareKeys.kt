package com.tenezis.radiotest

/**
 * Touches relevées sur une PNC360S (Android 7.1.2) le 13/12/2026.
 * Le firmware envoie une diffusion système à chaque appui et relâchement de PTT et SOS.
 */
object HardwareKeys {
    /** Extras : "action" (0 = appui, 1 = relâchement) et "keycode". */
    const val ACTION_KEY = "key.intent.action.onkeyevent"
    /** Émise environ 20 ms avant [ACTION_KEY] au relâchement du PTT, sans extra. */
    const val ACTION_PTT_RELEASE = "com.slacorp.eptt.android.PTT_RELEASE"

    const val PTT = 142 // KEYCODE_F12, scancode 88
    const val SOS = 132 // KEYCODE_F2, scancode 62
}
