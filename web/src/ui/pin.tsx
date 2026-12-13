import { useState } from 'preact/hooks';
import { pinPrompt } from '../lib/session';
import { Sheet, Button, TextField } from './kit';

/** PinSheet answers lib/session askPIN(). */
export function PinSheet() {
  const p = pinPrompt.value;
  const [pin, setPin] = useState('');
  if (!p) return null;
  const done = (v: string | null) => { pinPrompt.value = null; setPin(''); p.resolve(v); };
  return (
    <Sheet title="Enter your PIN" desc="Your Hub asks for your PIN before remote control, terminal, files or power actions." onClose={() => done(null)}
      footer={<><Button onClick={() => done(null)}>Cancel</Button><Button variant="primary" disabled={pin.length < 4} onClick={() => done(pin)}>Continue</Button></>}>
      <form onSubmit={(e) => { e.preventDefault(); if (pin.length >= 4) done(pin); }}>
        <TextField label="PIN" type="password" inputMode="numeric" autoComplete="off" value={pin} onInput={setPin} error={p.error} mono />
      </form>
    </Sheet>
  );
}
