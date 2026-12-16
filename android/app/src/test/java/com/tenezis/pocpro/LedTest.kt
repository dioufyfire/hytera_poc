package com.tenezis.pocpro

import org.junit.Assert.assertEquals
import org.junit.Test

class LedTest {
    private val online = PttState(Connection.CONNECTED)

    @Test
    fun couleurSelonLEtat() {
        assertEquals(Led.Light.OFFLINE, Led.lightFor(PttState(Connection.CONNECTING)))
        assertEquals(Led.Light.OFF, Led.lightFor(PttState(Connection.NOT_CONFIGURED)))
        assertEquals(Led.Light.OFF, Led.lightFor(online))
        assertEquals(Led.Light.TALK, Led.lightFor(online.copy(speaker = "Accueil")))
        assertEquals(Led.Light.TALK, Led.lightFor(online.copy(talk = Talk.TALKING)))
        assertEquals(Led.Light.MISSED, Led.lightFor(online.copy(missed = 2)))
        assertEquals(Led.Light.TALK, Led.lightFor(online.copy(missed = 2, replaying = "Accueil")))
    }
}
