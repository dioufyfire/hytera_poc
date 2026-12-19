package com.tenezis.pocpro

const val TAG = "PocPro"

class Group(val id: Int, val name: String)

/** Quelqu'un de connecté que l'on peut appeler. */
class Contact(val session: Long, val label: String)

enum class Connection { NOT_CONFIGURED, CONNECTING, REFUSED, REPLACED, BAD_CERTIFICATE, CONNECTED }

/** Message écrit, pas encore lu. */
class TextMessage(val id: Long, val label: String, val group: Int, val text: String)

/** Notre propre prise de parole, ou un court message à sa place. */
enum class Talk(val label: Int) {
    NONE(0),
    WAITING(R.string.wait),
    TALKING(R.string.talk),
    DENIED(R.string.denied),
    CUT(R.string.cut),
    MIC_ERROR(R.string.mic_error),
    NOBODY(R.string.nobody),
    UNREACHABLE(R.string.unreachable),
    CALL_ENDED(R.string.call_ended),
    TEXT_SENT(R.string.text_sent),
    TEXT_FAILED(R.string.text_failed),
}

/** Ce que l'écran affiche. */
data class PttState(
    val connection: Connection = Connection.CONNECTING,
    val name: String = "", // nom de la radio dans la console
    val groups: List<Group> = emptyList(),
    val group: Int = 0, // pendant un appel privé, son canal
    val call: String? = null, // correspondant de l'appel privé en cours
    val texts: List<TextMessage> = emptyList(), // à lire, du plus ancien au plus récent
    val history: List<TextMessage> = emptyList(), // déjà lus, du plus ancien au plus récent, gardés jusqu'au redémarrage
    val quickTexts: List<String> = emptyList(), // réponses que l'on peut envoyer
    val online: Int = 0,
    val speaker: String? = null,
    val talk: Talk = Talk.NONE,
    val sos: SosState = SosState.NONE,
    val alarms: List<Alarm> = emptyList(), // SOS des autres radios, en cours
    val askAlive: Boolean = false, // travailleur isolé : la radio attend un appui
    val announce: Boolean = false, // la parole en cours est une annonce générale
    val missed: Int = 0, // messages manqués pendant une coupure, à écouter
    val replaying: String? = null, // message manqué en cours de rejeu : qui parlait
    val offDuty: Boolean = false, // l'agent s'est mis hors service : plus de localisation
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

        /** Réponse à [PttService.contacts]. */
        var onContacts: ((List<Contact>) -> Unit)? = null
    }
}
