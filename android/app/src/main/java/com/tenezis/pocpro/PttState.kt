package com.tenezis.pocpro

const val TAG = "PocPro"

class Group(val id: Int, val name: String)

enum class Connection { NOT_CONFIGURED, CONNECTING, REFUSED, REPLACED, BAD_CERTIFICATE, CONNECTED }

/** Notre propre prise de parole. */
enum class Talk { NONE, WAITING, TALKING, DENIED, CUT, MIC_ERROR }

/** Ce que l'écran affiche. */
data class PttState(
    val connection: Connection = Connection.CONNECTING,
    val groups: List<Group> = emptyList(),
    val group: Int = 0,
    val online: Int = 0,
    val speaker: String? = null,
    val talk: Talk = Talk.NONE,
    val sos: SosState = SosState.NONE,
    val alarms: List<Alarm> = emptyList(), // SOS des autres radios, en cours
) {
    companion object {
        /** État courant, écrit par le service et lu par l'écran, sur le thread principal. */
        var current = PttState()
            set(value) {
                if (field == value) return
                field = value
                onChange?.invoke()
            }
        var onChange: (() -> Unit)? = null
    }
}
