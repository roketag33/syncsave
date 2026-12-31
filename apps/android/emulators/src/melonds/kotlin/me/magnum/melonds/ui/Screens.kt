package me.magnum.melonds.ui

import android.app.Activity
import android.content.Intent
import android.os.Bundle

// The screens the fake melonDS shows: nothing of melonDS but their names.

/** Opens another of its screens when a test asks: "open" is its class. */
abstract class Fake : Activity() {
    private fun open(asked: Intent) {
        val name = asked.getStringExtra("open") ?: return
        startActivity(Intent().setClassName(packageName, "me.magnum.melonds.ui.$name"))
    }

    override fun onCreate(saved: Bundle?) {
        super.onCreate(saved)
        if (saved == null) open(intent)
    }

    override fun onNewIntent(intent: Intent) {
        super.onNewIntent(intent)
        open(intent)
    }
}
