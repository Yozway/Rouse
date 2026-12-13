import { whySheet, wake } from '../lib/actions';
import { devices } from '../api/live';
import { Sheet, Button } from '../ui/kit';

const GUIDE = 'https://github.com/Yozway/Rouse/blob/main/docs/guides/';

/** "Why didn't it wake?" (03 §6.4 step 4). */
export function WhySheet() {
  const id = whySheet.value;
  if (!id) return null;
  const d = devices.value[id];
  const close = () => { whySheet.value = null; };
  return (
    <Sheet title={`Why didn't ${d?.name ?? 'it'} wake up?`} desc="These are the three most common reasons. Check them in this order." onClose={close}
      footer={<><Button onClick={close}>Close</Button><Button variant="primary" onClick={() => { close(); wake(id); }}>Try again</Button></>}>
      <details class="card" style={{ padding: '4px 16px' }}>
        <summary>Wake-on-LAN is off in the BIOS</summary>
        <p class="muted" style={{ paddingBottom: 12 }}>Restart the PC, open the BIOS/UEFI setup (usually Del or F2), and turn on "Wake on LAN" or "Power on by PCI-E". Also enable it on the network adapter in Device Manager. <a href={GUIDE + '07-wake-on-lan.md'} target="_blank" rel="noreferrer">Step-by-step guide</a></p>
      </details>
      <details class="card mt2" style={{ padding: '4px 16px' }}>
        <summary>It isn't plugged in with a network cable</summary>
        <p class="muted" style={{ paddingBottom: 12 }}>Wake-on-LAN works reliably only over Ethernet. Most laptops and Wi-Fi adapters can't be woken from full shutdown. Sleep often still works.</p>
      </details>
      <details class="card mt2" style={{ padding: '4px 16px' }}>
        <summary>Windows Fast Startup is on</summary>
        <p class="muted" style={{ paddingBottom: 12 }}>Fast Startup stops the network card from listening after shut down. Turn it off in Control Panel → Power Options → "Choose what the power buttons do". <a href={GUIDE + '07-wake-on-lan.md'} target="_blank" rel="noreferrer">More help</a></p>
      </details>
      {d && !d.macs?.length && <p class="caption mt4 danger-text">Rouse doesn't know this device's network card address (MAC) yet. Add it in the device's Settings.</p>}
    </Sheet>
  );
}
