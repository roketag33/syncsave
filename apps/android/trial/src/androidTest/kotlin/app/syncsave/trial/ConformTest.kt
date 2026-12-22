package app.syncsave.trial

import android.os.Bundle
import androidx.test.platform.app.InstrumentationRegistry
import app.syncsave.core.mobiletest.Mobiletest
import app.syncsave.core.mobiletest.Outside
import app.syncsave.core.mobiletest.Suite
import java.io.File
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Assert.fail
import org.junit.Before
import org.junit.Test
import org.junit.runner.RunWith
import org.junit.runners.Parameterized

private val KINDS = listOf(Mobiletest.KindFolder, Mobiletest.KindFile)

private fun runCases(suite: Suite, where: String) {
    val failures = suite.cases().lines().mapNotNull { name ->
        runCatching { suite.run(name) }.exceptionOrNull()?.let { "$name: ${it.message}" }
    }
    suite.log().lines().filter { it.isNotEmpty() }.forEach { report("$where: $it") }
    if (failures.isNotEmpty()) fail(failures.joinToString("\n"))
    report("$where: suite de conformité verte (${suite.cases().lines().size} contrôles)")
}

/** The suite of the Core on the private files of the application. */
class FilesTest {
    private val suite = suite(context, null, Outside { path, data -> File(path).writeBytes(data) })

    @Test
    fun conform() = runCases(suite, "fichiers")

    @Test
    fun measure() = report("fichiers: durées en ms (empreinte, écriture), 200 fichiers et 20 Mo: ${suite.measure(200, 20L shl 20)}")
}

/** Second process: the same suite through SAF, with the access kept. */
@RunWith(Parameterized::class)
class ConformTest(private val place: Place) {
    @Before
    fun clean() = reset(place)

    @Test
    fun conform() = runCases(suiteOf(place), "$place")

    /** INV-2, seen from the provider: the files are put there by the
     *  emulator, then the Core alone measures and writes. */
    @Test
    fun deniedStayClosed() {
        if (place == Place.SHARED) return // no log there; the suite checks it from the Core
        val denied = listOf("Jeu.sfc", "prod.keys", "data/x.nsp", "firmware/f.dat", "data/bios.bin")
        for (name in denied + listOf("Jeu.srm", "data/save.bin")) {
            outside(place).write("/scope/$name", name.toByteArray())
        }
        val saves = app.syncsave.core.mobile.Saves(app.syncsave.saf.SafDocuments(context, place.tree(context)!!))
        val file = app.syncsave.core.mobile.Save().apply { dir = "/scope"; setFile("Jeu.srm") }
        val folder = app.syncsave.core.mobile.Save().apply { dir = "/scope"; patterns = "**" }
        assertTrue(saves.versionID(file).startsWith("sha256:"))
        assertTrue(saves.versionID(folder).startsWith("sha256:"))
        assertEquals(
            setOf("scope/Jeu.srm", "scope/data/save.bin"),
            names(place, "opened").toSet(),
        )
        report("$place: aucun fichier de la liste de refus ouvert, vu du fournisseur")
    }

    @Test
    fun random() {
        val asked = InstrumentationRegistry.getArguments().getString("seed")
        val seed = asked?.toLong() ?: System.nanoTime()
        val suite = suiteOf(place)
        for (kind in KINDS) {
            report("$place: suite aléatoire $kind, graine $seed")
            suite.random(kind, seed, 40)
        }
        suite.log().lines().filter { it.isNotEmpty() }.forEach { report("$place: $it") }
    }

    /** INV-3, INV-7: a process killed at each event of a write. */
    @Test
    fun killed() {
        for (kind in KINDS) {
            val cut = suiteOf(place).newCut(kind)
            val events = cut.events()
            val held = mutableMapOf<String, Int>()
            for (event in 1..events) {
                cut.prepare()
                assertTrue("event $event did not kill the writer", writerDies(kind, event))
                try {
                    held.merge(cut.check(), 1, Int::plus)
                } catch (e: Exception) {
                    fail("$kind, killed at event $event of $events: ${e.message}")
                }
            }
            report("$place: $kind, processus tué à $events moments, version entière à chaque fois: $held")
        }
    }

    private fun writerDies(kind: String, event: Long): Boolean =
        try {
            requireNotNull(context.contentResolver.acquireUnstableContentProviderClient("app.syncsave.trial.writer")).use {
                it.call(kind, place.name, Bundle().apply { putLong("event", event) })
            }
            false
        } catch (e: android.os.DeadObjectException) {
            true
        }

    @Test
    fun measure() {
        report("$place: durées en ms (empreinte, écriture), 200 fichiers et 20 Mo: ${suiteOf(place).measure(200, 20L shl 20)}")
    }

    companion object {
        @JvmStatic
        @Parameterized.Parameters(name = "{0}")
        fun places() = Place.entries.toList()
    }
}
