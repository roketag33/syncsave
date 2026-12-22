// The Decky panel (ECR-30), mounted in the content of the plugin: a thin
// view of PanelState. X syncs, B goes up one level (on the panel itself it
// lets Steam close the menu), and the help bar names the active buttons.
import { Focusable, PanelSection, PanelSectionRow, type GamepadEvent } from '@decky/ui';
import { useEffect, useReducer } from 'react';

import type { Backend } from '../backend';
import type { Controller } from '../controller';
import type { FirstLaunch } from '../model/firstlaunch';
import { PanelState } from '../model/panelstate';
import { browserStore } from '../settings';
import { css, text, toneColors } from '../styles';
import { realTimers } from '../timers';
import { AllGames } from './AllGames';
import { DeviceScreen } from './DeviceScreen';
import { HistoryScreen } from './HistoryScreen';
import { LinkScreen } from './LinkScreen';
import { Pairing } from './Pairing';
import { RowItem } from './RowItem';
import { UpdateScreen } from './UpdateScreen';

const gaugeTickMs = 50;

/**
 * The state of the panel, made once per load of the plugin: it outlives one
 * opening of the menu, so that a request in flight when the menu closes is
 * neither sent twice nor its outcome lost (followup review, 2026-12-11).
 */
export function createPanelState(backend: Backend, controller: Controller, firstLaunch: FirstLaunch): PanelState {
  return new PanelState({
    backend,
    timers: realTimers,
    lang: () => controller.language,
    decide: (entries) => controller.decide(entries, 'panel'),
    store: browserStore(),
    onNames: (names) => controller.setEmulatorNames(names),
    onStatus: (status) => void firstLaunch.onStatus(status),
  });
}

export interface PanelProps {
  state: PanelState;
}

export function Panel({ state }: PanelProps) {
  const [, render] = useReducer((n: number) => n + 1, 0);

  useEffect(() => {
    state.attach(() => render());
    return () => state.detach();
  }, [state]);

  // The gauge fills while A is held, and the pairing countdown moves.
  useEffect(() => {
    const id = globalThis.setInterval(() => {
      const p = state.progress();
      if ((p > 0 && p < 1) || state.pairing.state.step === 'joining') render();
    }, gaugeTickMs);
    return () => globalThis.clearInterval(id);
  }, [state]);

  const view = state.view();
  const top = state.nav.top;
  const onCancel = (e: GamepadEvent) => {
    if (state.back()) e.stopPropagation();
  };

  let body;
  if (top?.kind === 'update' && view.lines !== undefined) {
    body = <UpdateScreen state={state} view={view} />;
  } else if (view.rows.length === 0 && view.code === undefined && view.note === undefined && view.loading) {
    body = <div style={text.detail}>…</div>;
  } else if (view.code !== undefined || view.rows.some((r) => r.kind === 'join')) {
    body = <Pairing state={state} view={view} />;
  } else if (top?.kind === 'all_games' || top?.kind === 'history_games') {
    body = <AllGames state={state} view={view} />;
  } else if (top?.kind === 'history') {
    body = <HistoryScreen state={state} view={view} />;
  } else if (top?.kind === 'device') {
    body = <DeviceScreen state={state} view={view} />;
  } else if (top?.kind === 'purchase' || top?.kind === 'account_link') {
    body = <LinkScreen view={view} />;
  } else {
    // The pairing wait (starting, joining before its code, linked) has only a note.
    body = (
      <>
        {view.note && <div style={text.detail}>{view.note}</div>}
        {view.rows.map((row, i) => (
          <div key={row.id}>
            {view.recentFrom === i && <div style={{ ...text.detail, marginTop: 8 }}>{view.recentLabel}</div>}
            <RowItem state={state} row={row} index={i} focused={view.focus === i} />
          </div>
        ))}
      </>
    );
  }

  return (
    <Focusable onCancelButton={onCancel} onSecondaryButton={() => state.button({ button: 'X', down: true })}>
      <style>{css}</style>
      <PanelSection>
        {/* The title in text.title (20 px): PanelSection's own heading is below the 16 px floor. */}
        {view.depth > 0 && view.title && (
          <PanelSectionRow>
            <div style={text.title}>{view.title}</div>
          </PanelSectionRow>
        )}
        {view.global && (
          <PanelSectionRow>
            <div style={{ ...text.body, color: toneColors[view.global.tone] }}>
              {view.global.icon} {view.global.label}
            </div>
          </PanelSectionRow>
        )}
        {/* Story 5.3: the licence screen at the head of the panel (ECR-27), never a modal nor a toast. */}
        {view.licence && (
          <PanelSectionRow>
            <div role="status" style={{ ...text.body, borderLeft: `4px solid ${toneColors[view.licence.tone]}`, paddingLeft: 8 }}>
              <div style={text.title}>{view.licence.title}</div>
              <div>{view.licence.text}</div>
            </div>
          </PanelSectionRow>
        )}
        {view.message && (
          <PanelSectionRow>
            <div role="status" style={text.body}>
              {view.message}
            </div>
          </PanelSectionRow>
        )}
        <PanelSectionRow>{body}</PanelSectionRow>
        {view.help.length > 0 && (
          <PanelSectionRow>
            <div style={text.help}>{view.help.map((h) => `${h.button}: ${h.label}`).join(' · ')}</div>
          </PanelSectionRow>
        )}
      </PanelSection>
    </Focusable>
  );
}
