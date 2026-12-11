// hold-to-confirm (DESIGN.md): the gauge fills in 800 ms while A is held.
import { holdGauge } from '../styles';

export function HoldGauge({ progress }: { progress: number }) {
  const width = `${Math.round(Math.max(0, Math.min(1, progress)) * 100)}%`;
  return (
    <div style={{ height: holdGauge.height, background: holdGauge.track, borderRadius: 4, overflow: 'hidden' }}>
      <div style={{ height: '100%', width, background: holdGauge.fill }} />
    </div>
  );
}
