<p align="center"><img src="bilder/titel-en.jpg" alt="HomePit, the Swiss Army knife for your home cockpit"></p>

# HomePit

**The Swiss Army knife for your home cockpit.** Turn your monitors into cockpit windows and control the aircraft from your tablet. Free, for Microsoft Flight Simulator 2020 and the FlyByWire A32NX.

**English** · [Deutsch](README.de.md) · [Download](https://github.com/clatronic/homepit/releases/latest/download/homepit-setup.exe) · [Report a problem](../../issues)

HomePit does two things:

- **It fits the simulator to your monitors.** You say how big they are and where they stand. HomePit works out the angles and the zoom, and every monitor becomes a window of your cockpit.
- **It brings the cockpit to your tablet, phone or a second PC.** They open HomePit in the browser, with nothing to install there.

**The tour as a video:** every feature in just under five minutes, no sound.

https://github.com/user-attachments/assets/e0b902f0-334a-4c0f-9e63-cb4c94e499c2

> **Private project.** HomePit is a hobby project made in spare time. There is no company behind it and nothing is sold. There is no entitlement to support or updates, and you use it at your own risk.

> **Test version, please help.** Not everything has been tested in the real simulator yet. Give HomePit a try and [tell me](../../issues) what works and what does not.

## Your monitors become cockpit windows

<img src="bilder/umschalten-en.gif" alt="Animation: three monitors with 27, 34 and 24 inches switch between cockpit, scenery and scenery with window frames" width="820">

<sub>Three monitors in three different sizes, pictures from the real simulator.</sub>

The simulator does not know how your monitors stand, so the pictures often do not fit together. HomePit sets this up for your desk:

- **Different sizes:** your monitors do not have to match. Each one can have its own size and resolution, like the three in the picture above.
- **Correct angles:** from size, distance and gap, HomePit works out how far the sides are turned towards you and what they have to show.
- **Your picture:** only the scenery for a cockpit with real window frames, the scenery with the frames of your aircraft, or the whole cockpit with instruments.
- **Your seat:** captain, middle or copilot.
- **Each monitor on its own:** frames, rain, wipers and ice can be set separately.
- **Nothing bought yet?** The planner works out how many monitors fit in your room and how big they should be. There is an assistant for projectors too.

### How to set them up

<img src="bilder/monitore-en.gif" alt="Animation: assign the monitors, measure, enter the values" width="820">

1. Close the simulator. Open “Set up”, then “Monitors”. On the PC, Ctrl+Alt+E also opens the menu.
2. Tap “Set up monitors”. Tell the assistant which monitor is where and enter what you measured. A picture shows you what to measure.
3. Start the simulator and choose under “View” what the monitors show and which seat you are in.

The first time, HomePit calculates the window frames from the aircraft you have installed. This takes one to two minutes. If you do not like the result, “Undo the setup” brings back your old settings.

### Choose the view

One tap changes all monitors, from the PC or the tablet. Window frames, raindrops, wipers and ice each have their own switch.

<img src="bilder/blick-en.gif" alt="Animation: choose view, seat and effects" width="820">

This is how rain with the wiper looks on the monitor:

<img src="bilder/regen-en.gif" alt="Animation: raindrops on the glass, the wiper is running" width="720">

<sub>From the real simulator, brightened.</sub>

### Look around with your head

New: **head tracking**. Turn your head, and the view in the simulator's cockpit turns with it. It is meant for one person and works in the “Cockpit” view. With the scenery it pauses.

- **Webcam:** A normal webcam on the simulator PC sees your head. This has not been tested in the real simulator yet, so please [tell me](../../issues) how it goes.
- **Phone app:** The app is not available for download yet. I will publish it if enough people want it. Would you like to have it? [Tell me here](https://github.com/clatronic/homepit/issues/1). Until then, head tracking works with a webcam.

<img src="bilder/kopfblick-en.gif" alt="Animation: the head turns a little, the view in the cockpit turns further" width="660">

<sub>The picture on the monitor comes from the real simulator, the head is drawn and its movement is scripted.</sub>

One monitor is enough. The view turns further than your head, so you keep the monitor in sight.

Switch it on under “View”, “Headtracking”, ideally before you start the simulator. The first time, tap “Get opentrack” there. HomePit then downloads a small file of the free program [opentrack](https://github.com/opentrack/opentrack) from its page and checks it.

<img src="bilder/headtracking-en.gif" alt="Animation: switch on head tracking, the view follows your head" width="820">

<sub>The animation shows simulated data.</sub>

## The cockpit on your tablet

![Short film: overview, displays, overhead panel, map, weather and copilot opened one after another](bilder/film-en.gif)

<sub>The real interface on a tablet, with a simulated flight. The bright dot is the finger.</sub>

## What can it do?

Tap a feature and a short animation shows you how it works. All of them show the real interface with a simulated flight.

<details open>
<summary><b>Displays on your tablet:</b> PFD, ND, E/WD, SD, ISIS and FCU, plus flyPad and MCDU to operate</summary>
<br>

<img src="bilder/anzeigen-en.gif" alt="Animation: Displays on your tablet" width="820">

</details>

<details>
<summary><b>Overhead panel to tap:</b> if a button is too small for your finger, the first tap zooms in</summary>
<br>

<img src="bilder/deckenpanel-en.gif" alt="Animation: Overhead panel to tap" width="820">

</details>

<details>
<summary><b>Live map:</b> route from the flight computer, airports, frequencies and taxi charts</summary>
<br>

<img src="bilder/karte-en.gif" alt="Animation: Live map" width="820">

</details>

<details>
<summary><b>Weather and time:</b> ten kinds of weather with one tap, wind to suit the runway, plus morning, noon, evening or night</summary>
<br>

<img src="bilder/wetter-en.gif" alt="Animation: Weather and time" width="820">

</details>

<details>
<summary><b>Copilot:</b> announces the next step, explains it and reads the checklists</summary>
<br>

<img src="bilder/copilot-en.gif" alt="Animation: Copilot" width="820">

</details>

<details>
<summary><b>Practise failures:</b> from engine fire to bird strike, at once or at the right moment</summary>
<br>

<img src="bilder/ausfaelle-en.gif" alt="Animation: Practise failures" width="820">

</details>

<details>
<summary><b>Review your landing:</b> how soft, where on the runway, and what to improve next time</summary>
<br>

<img src="bilder/landung-en.gif" alt="Animation: Review your landing" width="820">

</details>

<details>
<summary><b>Flight instructor:</b> sees your instruments and answers questions, even without AI</summary>
<br>

<img src="bilder/fluglehrer-en.gif" alt="Animation: Flight instructor" width="820">

</details>

<details>
<summary><b>Fly real flights:</b> find a flight from today or yesterday and fly it yourself. You usually need a free OpenSky account. The animation shows sample data</summary>
<br>

<img src="bilder/echtefluege-en.gif" alt="Animation: Fly real flights" width="820">

</details>

<details>
<summary><b>Save your settings:</b> bring back view, weather and windows with one tap, or with every new flight if you like</summary>
<br>

<img src="bilder/speichern-en.gif" alt="Animation: Save your settings" width="820">

</details>

Also: callouts such as “V one” and “Rotate” from the PC, and voice control through Wingman AI. HomePit comes in nine languages. The copilot and the instructor speak English and German.

## What do you need?

- A Windows PC with Microsoft Flight Simulator **2020**. The 2024 simulator is not supported yet.
- The free [FlyByWire A32NX](https://flybywiresim.com), tested with stable version 2020.15.0.
- For a tablet or phone: a current browser, on the same Wi-Fi as the PC.
- For the MCDU: SimBridge by FlyByWire.

## Install

1. **Close the simulator.**
2. Download [homepit-setup.exe](https://github.com/clatronic/homepit/releases/latest/download/homepit-setup.exe) (23 MB) and run it. You do not need administrator rights.
3. **Windows will probably warn you** with “Windows protected your PC”. The reason is that HomePit is not signed, because a certificate costs money every year. Click “More info”, then “Run anyway”. Only download HomePit from this page. The checksum is next to the file on the [release page](https://github.com/clatronic/homepit/releases/latest).
4. If the Windows firewall asks, allow **private networks**. Otherwise your tablet cannot connect.
5. The overview opens in your browser. Tap “Connect a tablet or phone” at the top to see a QR code and a PIN. Scan the code, or type the address and PIN on your tablet.

   <img src="bilder/verbinden-en.gif" alt="Animation: connect a tablet with QR code and PIN" width="820">

6. Start the simulator and load a flight with the A32NX.

At the top of the overview, “Is everything ready?” shows in green, yellow and red whether something is missing, and what to do about it.

### New versions

When HomePit starts, and then once a day, it asks GitHub whether there is a new version. If there is one, it asks you whether to install it. Nothing happens without your yes, and never while the simulator is running. You can turn this off in the settings. Version 0.40 and older do not check yet, so download the new version yourself once.

## Start and open HomePit

**HomePit runs in the background.** It starts with Windows and sits as an icon at the bottom right, next to the clock. If you do not see it, click the small arrow “^” there. If you have quit it, start it again with “HomePit” in the Windows start menu. You can turn off the automatic start in the settings, where you can also add a desktop shortcut.

Click the icon to open the menu. A right-click also offers “Settings, address and PIN”, remembered windows and quit. The menu looks the same on the PC as on a tablet or phone. The address for other devices is at the very top.

### On the simulator PC

Click the icon, or open `http://localhost:8390` in the browser. `localhost` means “this PC”, so that address only works there. If the browser asks for a PIN, use the icon instead, then you do not need one.

While HomePit is running, these keys work even in the middle of a flight:

| Keys | What happens |
|---|---|
| Ctrl+Alt+E | open the menu on top of the simulator |
| Ctrl+Alt+A | to the normal cockpit and back |
| Ctrl+Alt+F | frames and effects on or off |
| Ctrl+Alt+J | align the frames with the mouse |
| Ctrl+Alt+R | raindrops on or off |
| Ctrl+Alt+H | head tracking on or off |
| Ctrl+Alt+M | head tracking: set straight ahead again |
| Ctrl+Alt+Page Up, Page Down | head tracking: sit higher or lower |
| Ctrl+Alt+K | window frames follow your head, on or off |

### On a tablet, phone or another PC

1. Connect the device to the same Wi-Fi as the simulator PC.
2. On the simulator PC, right-click the HomePit icon and choose “Settings, address and PIN”.
3. Scan the QR code. Or type the address shown there into the browser of the device, and then the PIN.

The address is the IP address of your PC plus port 8390, for example `http://192.168.178.20:8390`. Your numbers will be different. HomePit often shows the address without `:8390`, then both work. `localhost` does not work on other devices, because the device would look for itself there.

You can change most settings there too. The PIN, signing devices out and the AI for the instructor are only on the PC. Each device needs the PIN only once. Tip: give the PC a fixed IP address in your router, then the address always stays the same.

## If something does not work

| Problem | What helps |
|---|---|
| The tablet cannot find the PC | Both must be on the same Wi-Fi, not a guest network. Allow HomePit for private networks in the Windows firewall. |
| “No data from the simulator” | Close the simulator, wait two minutes, start it again and load the A32NX. |
| Something is missing after an A32NX update | Let HomePit run for one to two minutes before you start the simulator. |
| The copilot is silent | Open its page once and tap it. The browser may not speak before that. |
| The MCDU stays empty | Start SimBridge on the PC. |

If that does not help, create a report in the settings with “Report a problem” and [open an issue](../../issues). HomePit removes the PIN, keys, names and addresses. Please still read the report first, because issues are public.

The full [manual](LIESMICH.md) is in German for now.

## What does HomePit change on your PC?

- **In the A32NX:** it extends `ExtrasHost/index.js`, `EFB/efb.js`, `cameras.cfg` and `layout.json`. To keep the aircraft out of the view outside, it also changes files in the `model` folder.
- **In the simulator:** it changes `UserCfg.opt`, but only if you set up monitors. It makes a copy first.
- **For other aircraft:** it adds a package of its own to the Community folder if you set up the view for them.

When you remove HomePit under “Installed apps” in Windows, it puts everything back. Close the simulator first.

## Security and privacy

- HomePit only uses the internet for features that need it: the check for new versions, the flyPad, the flight search, the file from opentrack, and the instructor if you choose an AI there. Your questions and the flight data then go to that provider.
- If you talk to the instructor and your browser cannot recognise speech by itself, it sends the recording to its maker, Google or Microsoft.
- Anyone with the PIN or QR code can control everything. Do not pass them on, and never open ports 80 and 8390 in your router.
- The camera picture used for head tracking and head movement is neither stored nor sent anywhere.

## Build it yourself

You need Go, [go-winres](https://github.com/tc-hib/go-winres) and NSIS. `quellcode/installer/build.sh` then builds both programs and the installer. Comments in the code are in English, the interface texts are in German with translations in `sprache/`.

## Thanks

HomePit would not exist without the work of others. Thank you to everyone behind these projects:

| Project | What HomePit owes to it |
|---|---|
| [FlyByWire Simulations](https://github.com/flybywiresim/aircraft) | the A32NX itself. Its displays and its flyPad run in HomePit, and the lettering of the overhead panel and four pictures come from it |
| [SimBridge](https://github.com/flybywiresim/simbridge) by FlyByWire | the MCDU in the browser |
| [Wingman AI](https://github.com/ShipBit/wingman-ai) by ShipBit | voice control |
| [Natural Earth](https://www.naturalearthdata.com) | countries and coastlines on the map |
| [OurAirports](https://ourairports.com/data/) | airports, frequencies and radio aids |
| [Mictronics](https://github.com/Mictronics/aircraft-database) | the aircraft database for real flights |
| [OpenSky Network](https://opensky-network.org) | the flight search |
| [Qwen3-TTS](https://github.com/QwenLM/Qwen3-TTS) | the artificial voice of the copilot |
| [YuNet](https://github.com/ShiqiYu/libfacedetection) by Shiqi Yu | the detection of head movement |
| [opentrack](https://github.com/opentrack/opentrack) | the file that connects head tracking with the simulator. HomePit does not include it, you fetch it with a button |
| [NoSleep.js](https://github.com/richtr/NoSleep.js) by Rich Tibbett | keeping the tablet screen on |

Thanks also to everyone working on Go and the libraries inside HomePit. They are listed with their licences in [LIZENZEN-DRITTER.txt](LIZENZEN-DRITTER.txt). None of these projects has reviewed or officially endorses HomePit.

## Licence

HomePit's source code is licensed under [GPL-3.0](LICENSE). Some content is not: the lettering of the overhead panel and four pictures come from the A32NX by **FlyByWire Simulations** ([CC BY-NC 4.0](https://creativecommons.org/licenses/by-nc/4.0/), modified). HomePit may therefore not be sold in this form. All details are in [LIZENZEN-DRITTER.txt](LIZENZEN-DRITTER.txt).

Microsoft Flight Simulator © Microsoft Corporation. HomePit was created under Microsoft's ["Game Content Usage Rules"](https://www.xbox.com/en-US/developers/rules) using assets from Microsoft Flight Simulator, and it is not endorsed by or affiliated with Microsoft.

HomePit is not an official product of FlyByWire Simulations, Microsoft, Asobo Studio or Airbus. For simulation only, not for real flying.
