package app.syncsave.trial

import org.junit.Assert.assertNotNull
import org.junit.Test
import org.junit.runner.RunWith
import org.junit.runners.Parameterized

/** First process: the player authorises each folder in the picker. */
@RunWith(Parameterized::class)
class GrantTest(private val place: Place) {
    @Test
    fun thePickerOpensOnTheFolderAndGivesTheAccess() {
        reset(place)
        assertNotNull(pick(place))
        report("$place: accès donné dans le sélecteur")
    }

    companion object {
        @JvmStatic
        @Parameterized.Parameters(name = "{0}")
        fun places() = Place.entries.toList()
    }
}
