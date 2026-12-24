package com.tenezis.pocpro

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class ScanTest {
    @Test
    fun `le releve garde les Wi-Fi les plus forts et les antennes connues`() {
        val wifi = (1..40).map { SeenWifi("00:11:22:33:44:%02x".format(it), -100 + it) }
        val voisine = SeenCell("lte", Int.MAX_VALUE, Int.MAX_VALUE, Int.MAX_VALUE, Int.MAX_VALUE, -100)
        val cells = List(3) { voisine } + List(10) { SeenCell("lte", 608, 1, 1234, 1000 + it, -90) }
        val json = Scan(wifi, cells, takenAt = 10_000, position = null).json(now = 52_000)
        assertEquals(42, json.getInt("age"))
        assertEquals(Scan.MAX_WIFI, json.getJSONArray("wifi").length())
        assertEquals(-60, json.getJSONArray("wifi").getJSONObject(0).getInt("dbm"))
        assertEquals(Scan.MAX_CELLS, json.getJSONArray("cells").length())
        assertEquals(1000, json.getJSONArray("cells").getJSONObject(0).getInt("cid"))
        assertFalse(json.has("position"))
        assertTrue("trop long pour le serveur (4096 octets)", json.toString().length < 3000)
    }
}
