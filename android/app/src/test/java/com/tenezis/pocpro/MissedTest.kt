package com.tenezis.pocpro

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class MissedTest {
    private var clock = 1_000_000L
    private val tracker = MissedTracker { clock }.apply { joined(1) }

    private fun hear(talk: Long, received: Int, sent: Int, group: Int = 1): Boolean {
        tracker.taken(talk, group, "Radio $talk")
        repeat(received) { tracker.frame(group) }
        return tracker.idle(talk, sent)
    }

    @Test
    fun messageEntenduOuManque() {
        assertFalse(hear(10, 50, 50))
        assertEquals(10L, tracker.lastHeard)
        assertFalse(hear(11, 36, 50)) // 72 % : assez pour comprendre
        assertTrue(hear(12, 20, 50))
        assertEquals(11L, tracker.lastHeard)
        assertEquals(listOf(12L), tracker.messages.map { it.talk })
        assertEquals("Radio 12", tracker.messages[0].label)
    }

    @Test
    fun ignoreCeQuiNeSuitPas() {
        assertFalse(tracker.idle(5, 50)) // début non vu
        tracker.taken(6, 2, "Autre groupe")
        repeat(3) { tracker.frame(2) }
        assertFalse(tracker.idle(6, 50))
        assertTrue(tracker.messages.isEmpty())
    }

    @Test
    fun reponseDuServeur() {
        hear(10, 50, 50)
        hear(11, 50, 50)
        val found = (9L..17L).map { MissedMessage(it, "R$it", clock, true) }
        assertTrue(tracker.fromServer(found))
        // Au plus 5, les plus récents, sans ceux entendus en entier.
        assertEquals(listOf(13L, 14L, 15L, 16L, 17L), tracker.messages.map { it.talk })
        assertFalse(tracker.fromServer(found.takeLast(2)))
        tracker.done(13)
        assertEquals(4, tracker.messages.size)
    }

    @Test
    fun oublieLesVieuxMessagesEtLAutreGroupe() {
        hear(10, 0, 50)
        clock += MissedTracker.MAX_AGE_MS + 1
        assertTrue(tracker.messages.isEmpty())
        hear(11, 50, 50)
        tracker.joined(2)
        assertEquals(0L, tracker.lastHeard)
    }

    @Test
    fun repereGardeAuRedemarrage() {
        val after = MissedTracker { clock }.apply { restore(1, 42) }
        after.joined(1)
        assertEquals(42L, after.lastHeard)
        after.joined(2)
        assertEquals(0L, after.lastHeard)
    }

    @Test
    fun paquetsDuServeur() {
        val body = byteArrayOf(0, 2, 7, 8, 0, 1, 9, 0, 5, 1) // le dernier est tronqué
        assertEquals(listOf(listOf<Byte>(7, 8), listOf<Byte>(9)), MissedPlayer.parsePackets(body).map { it.toList() })
    }
}
