package app.syncsave.trial

import app.syncsave.core.mobiletest.Mobiletest
import org.junit.Assert.assertNotNull
import org.junit.Test

/** After a restart of the device, in a new process: no picker any more. */
class AfterRebootTest {
    @Test
    fun theAccessIsStillThere() {
        for (place in Place.entries) {
            assertNotNull("$place", place.tree(context))
            reset(place)
            val suite = suiteOf(place)
            for (kind in listOf(Mobiletest.KindFolder, Mobiletest.KindFile)) suite.run("write, $kind")
        }
        report("accès lu et écrit après un redémarrage, dans les quatre dossiers")
    }
}
