package com.tenezis.pocpro

/**
 * Touches de la PNC360S, relevées pendant la phase 0.
 * Le firmware envoie des diffusions, reçues même quand l'app n'est pas à l'écran.
 */
object HardwareKeys {
    /** Extras : "action" (0 = appui, 1 = relâchement) et "keycode". */
    const val ACTION_KEY = "key.intent.action.onkeyevent"

    /** Émise environ 20 ms avant [ACTION_KEY] au relâchement du PTT, sans extra. */
    const val ACTION_PTT_RELEASE = "com.slacorp.eptt.android.PTT_RELEASE"

    const val PTT = 142
    const val SOS = 132

    /**
     * Permission exigée de l'émetteur des diffusions. Seul le système la possède : sans elle,
     * une autre app pourrait simuler un appui et ouvrir le micro.
     */
    const val SENDER_PERMISSION = "android.permission.INJECT_EVENTS"
}
