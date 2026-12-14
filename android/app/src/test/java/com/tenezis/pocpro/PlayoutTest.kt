package com.tenezis.pocpro

import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test
import java.util.Random

class PlayoutTest {
    /** Réseau, horloge et haut-parleur simulés. [arrivals] : instant d'arrivée en ms de chaque trame. */
    private class World(arrivals: List<Pair<Int, Frame>>, private val endAt: Int) : Playout.Source, Playout.Output {
        private val network = ArrayDeque(arrivals.sortedBy { it.first })
        var now = 0.0
        private var emptyAt = -1.0 // fin du son déjà écrit
        private var started = false
        var holes = 0
        var written = 0
        val delays = mutableMapOf<Int, Int>() // par trame, quand elle est jouée
        private var decoding = -1
        val tags = mutableListOf<Int>() // premier octet des trames jouées, 0 pour une trame inventée

        override fun poll(ms: Long): Frame? {
            val next = network.firstOrNull() ?: return null.also { now += ms }
            if (next.first > now + ms) { now += ms; return null }
            now = maxOf(now, next.first.toDouble())
            return network.removeFirst().second
        }

        override fun waiting() = network.count { it.first <= now }
        override fun ending() = now >= endAt
        override fun sleep(ms: Long) { now += ms }
        override fun start() { started = true; emptyAt = now }
        override fun pendingMs() = maxOf(0.0, emptyAt - now).toInt()

        override fun write(pcm: ShortArray, samples: Int) {
            if (now > emptyAt) { if (written > 0) holes++; emptyAt = now }
            if (decoding >= 0) delays[decoding] = (emptyAt - decoding * PACKET_MS).toInt()
            emptyAt += samples * 1000.0 / PLAY_RATE
            if (emptyAt - now > CAPACITY_MS) now = emptyAt - CAPACITY_MS // tampon plein : write attend
            written += samples
        }

        fun done() = network.isEmpty()
        val decoder = Playout.Decoder { packet, out ->
            tags += packet?.get(0)?.toInt() ?: 0
            decoding = packet?.let { it[0] - 1 } ?: -1
            out.fill(1000)
            out.size
        }
    }

    private fun frame(seq: Int, speaker: Int = 1) = Frame(Frame.VOICE, 1, speaker, seq, byteArrayOf((seq % 100 + 1).toByte()))

    private fun message(count: Int, delay: (Int) -> Int) =
        List(count) { (it * PACKET_MS + delay(it)) to frame(it) }

    private fun run(playout: (Playout.Source) -> Playout, arrivals: List<Pair<Int, Frame>>, endAt: Int): Triple<World, Playout.Stats, Frame?> {
        val world = World(arrivals, endAt)
        val stats = Playout.Stats()
        val first = world.poll(2000)!!
        val following = playout(world).play(first, world, world.decoder, stats)
        return Triple(world, stats, following)
    }

    @Test
    fun reseauRegulier() {
        val (world, stats, _) = run({ Playout(it) }, message(50) { 20 }, 3020)
        assertEquals(50, stats.received)
        assertEquals(0, stats.filled + stats.lost + stats.caughtUpMs)
        assertEquals(0, world.holes)
        assertEquals((1..50).toList(), world.tags.filter { it != 0 })
    }

    @Test
    fun reseauIrregulierSansTrou() {
        for (seed in 0L until 200) {
            val random = Random(seed)
            var last = 0 // les trames gardent leur ordre et arrivent par paquets
            val arrivals = message(80) { random.nextInt(250) }.map { (at, f) -> last = maxOf(last, at); last to f }
            val (world, stats, _) = run({ Playout(it) }, arrivals, 80 * 60 + 250)
            assertEquals("graine $seed", 0, world.holes)
            assertEquals("graine $seed", 80, stats.received)
            assertEquals("graine $seed", 0, stats.lost)
            assertTrue(world.done())
        }
    }

    @Test
    fun laReserveGranditPuisDiminue() {
        lateinit var playout: Playout
        val source = object : Playout.Source {
            lateinit var world: World
            override fun poll(ms: Long) = world.poll(ms)
            override fun waiting() = world.waiting()
            override fun ending() = world.ending()
            override fun sleep(ms: Long) = world.sleep(ms)
        }
        playout = Playout(source)
        fun message(delay: (Int) -> Int): Playout.Stats {
            source.world = World(message(40, delay), 2600)
            return Playout.Stats().also { playout.play(source.poll(1000)!!, source.world, source.world.decoder, it) }
        }
        val late = { i: Int -> if (i % 10 == 5) 170 else 0 }
        assertTrue(message(late).filled > 0)
        val learned = playout.reserveMs
        assertTrue(learned > Playout.MIN_RESERVE_MS)
        repeat(3) { message(late) }
        assertEquals("la réserve apprise suffit", 0, message(late).filled)
        repeat(20) { message { 0 } }
        assertEquals(Playout.MIN_RESERVE_MS, playout.reserveMs)
    }

    @Test
    fun trameVraimentPerdue() {
        val (world, stats, _) = run({ Playout(it) }, message(30) { 0 }.filter { it.second.seq != 10 }, 1800)
        assertEquals(1, stats.lost)
        assertEquals(29, stats.received)
        assertEquals(0, world.holes)
    }

    @Test
    fun longRetardRattrape() {
        // Une coupure d'une seconde, puis tout arrive d'un coup.
        val (world, stats, _) = run({ Playout(it) }, message(100) { if (it in 10..20) 400 - (it - 10) * 40 else 0 }, 6000)
        assertEquals(100, stats.received)
        assertTrue("retard rattrapé : ${stats.caughtUpMs}", world.pendingMs() < 400)
        assertEquals(0, world.holes)
    }

    /** Retard de la voix en ms au moment où la trame [seq] est écrite : entre son départ et sa sortie du haut-parleur. */
    private fun World.delayOf(seq: Int) = delays.getValue(delays.keys.filter { it >= seq }.min())

    @Test
    fun reveilDuReseau() {
        // En 4G, une radio au repos met du temps à se réveiller : le début du message arrive en retard, d'un coup.
        for (wake in listOf(0, 300, 600, 1000, 1300)) {
            val (world, stats, _) = run({ Playout(it) }, message(80) { maxOf(50, wake - it * PACKET_MS) }, 80 * 60 + 100)
            println("réveil $wake ms : retard ${listOf(0, 8, 16, 33, 50, 79).map { world.delayOf(it) }}")
            assertEquals(80, stats.received)
            assertEquals(0, stats.lost)
            assertEquals(0, world.holes)
            assertTrue("réveil $wake", world.delayOf(50) < 350)
        }
    }

    @Test
    fun orateurSuivant() {
        val next = 600 to frame(0, speaker = 2)
        val (_, stats, following) = run({ Playout(it) }, message(8) { 0 } + next, 5000)
        assertEquals(8, stats.received)
        assertEquals(2, following?.speaker)
    }

    private companion object { const val CAPACITY_MS = 80 }
}
