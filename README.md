<p align="center"><img src="bilder/titel-en.jpg" alt="HomePit, the Swiss Army knife for your home cockpit"></p>

# HomePit

**The Swiss Army knife for your home cockpit.** Turn your monitors into cockpit windows and control the aircraft from your tablet. Free, for Microsoft Flight Simulator 2020 and the FlyByWire A32NX.

**English** · [Deutsch](README.de.md) · [Download](../../releases/latest) · [Report a problem](../../issues)

HomePit does two things:

- **It fits the simulator to your monitors.** You say how big they are and where they stand. HomePit works out the angles and the zoom, and every monitor becomes a window of your cockpit.
- **It brings the cockpit to your tablet, phone or a second PC.** They open HomePit in the browser, with nothing to install there.

> **Private project.** HomePit is a hobby project made in spare time. There is no company behind it and nothing is sold. There is no entitlement to support or updates, and you use it at your own risk.

> **Test version.** Much of it has been checked in the real simulator, some of it only with simulated data so far. See [What has been tested?](#what-has-been-tested)

## Your monitors become cockpit windows

![Three monitors showing only the scenery](bilder/monitore.jpg)

<sub>Three monitors side by side in the real simulator, set to “Scenery only”. Brightness adjusted.</sub>

The simulator does not know how your monitors stand, so the pictures often do not fit together. HomePit sets this up for your desk:

- **Different sizes:** every monitor can have its own size and resolution, for example 34 inches in the middle and two smaller ones at the sides.
- **Correct angles:** from size, distance and gap, HomePit works out how far the sides are turned towards you and what they have to show.
- **Your picture:** only the scenery for a cockpit with real window frames, the scenery with the frames of your aircraft, or the whole cockpit with instruments.
- **Your seat:** captain, middle or copilot.
- **Each monitor on its own:** frames, rain, wipers and ice can be set separately.
- **Nothing bought yet?** The planner works out how many monitors fit in your room and how big they should be. There is an assistant for projectors too.

### How to set them up

<img src="bilder/einrichten-en.png" alt="Assistant: assign the monitors, measure and enter the values" width="560">

1. Close the simulator. Open “Outside”, then “View”, or press Ctrl+Alt+E on the PC.
2. Tap “Monitors” and “Set up monitors”. Tell the assistant which monitor is where and enter what you measured. A picture shows you what to measure.
3. Start the simulator and choose under “View” what the monitors show and which seat you are in.

The first time, HomePit calculates the window frames from the aircraft you have installed. This takes one to two minutes. If you do not like the result, “Undo the setup” brings back your old settings.

## The cockpit on your tablet

![Short film: overview, displays, overhead panel, map, weather and copilot opened one after another](bilder/film-en.gif)

<sub>The real interface on a tablet, with a simulated flight. The bright dot is the finger.</sub>

## What can it do?

| | |
|---|---|
| ![Four cockpit displays](bilder/all-en.png) **Displays on your tablet:** PFD, ND, E/WD, SD, ISIS and FCU, plus a working flyPad and MCDU | ![Overhead panel](bilder/ovh-en.png) **Touch overhead panel:** zooms in by itself when a button is too small for your finger |
| ![Choosing the view outside](bilder/blick-en.jpg) **View outside:** change it for all monitors from the tablet too, with window frames, raindrops, wipers and ice | ![Copilot with checklist](bilder/cop-en.png) **Copilot:** calls out the next step, explains it and reads the checklists |
| ![Live map](bilder/map-en.png) **Live map:** route from the flight computer, airports, frequencies and taxi charts | ![Choosing the weather](bilder/wx-en.png) **Weather:** ten kinds of weather at a tap, with wind to match the runway |

Also included: practising failures, landing analysis, a flight instructor for questions, flying real flights, callouts such as “V one” and “Rotate” from the PC, and voice control through Wingman AI. HomePit comes in nine languages. The copilot and the instructor speak English and German.

## What do you need?

- A Windows PC with Microsoft Flight Simulator **2020**. The 2024 simulator is not supported yet.
- The free [FlyByWire A32NX](https://flybywiresim.com), tested with stable version 2020.15.0.
- For a tablet or phone: a current browser, on the same Wi-Fi as the PC.
- For the MCDU: SimBridge by FlyByWire.

## Install

1. **Close the simulator.**
2. Download `homepit-setup-….exe` from [Releases](../../releases/latest) and run it. You do not need administrator rights.
3. **Windows will probably warn you** with “Windows protected your PC”. The reason is that HomePit is not signed, because a certificate costs money every year. Click “More info”, then “Run anyway”. Only download HomePit from this page. Every release lists a checksum.
4. If the Windows firewall asks, allow **private networks**. Otherwise your tablet cannot connect.
5. The overview opens in your browser. “Open on a tablet or phone” shows a QR code and a PIN. Scan the code, or type the address and PIN on your tablet.
6. Start the simulator and load a flight with the A32NX.

At the top of the overview, “Is everything ready?” shows in green, yellow and red whether something is missing, and what to do about it.

## If something does not work

| Problem | What helps |
|---|---|
| The tablet cannot find the PC | Both must be on the same Wi-Fi, not a guest network. Allow HomePit for private networks in the Windows firewall. |
| “No data from the simulator” | Close the simulator, wait two minutes, start it again and load the A32NX. |
| Something is missing after an A32NX update | Let HomePit run for one to two minutes before you start the simulator. |
| The copilot is silent | Open its page once and tap it. The browser may not speak before that. |
| The MCDU stays empty | Start SimBridge on the PC. |

If that does not help, create a report in the settings with “Report a problem” and [open an issue](../../issues). HomePit removes the PIN, keys, names and addresses. Please still read the report first, because issues are public.

## What does HomePit change on your PC?

- **In the A32NX:** it extends `ExtrasHost/index.js`, `EFB/efb.js`, `cameras.cfg` and `layout.json`. To keep the aircraft out of the view outside, it also changes files in the `model` folder.
- **In the simulator:** it changes `UserCfg.opt`, but only if you set up monitors. It makes a copy first.
- **For other aircraft:** it adds a package of its own to the Community folder if you set up the view for them.

When you remove HomePit under “Installed apps” in Windows, it puts everything back. Close the simulator first.

## Security and privacy

- HomePit only uses the internet for features that need it: the flyPad, the flight search, and the instructor if you choose an AI there. Your questions and the flight data then go to that provider.
- If you talk to the instructor and your browser cannot recognise speech by itself, it sends the recording to its maker, Google or Microsoft.
- Anyone with the PIN or QR code can control everything. Do not pass them on, and never open ports 80 and 8390 in your router.
- The camera picture used for head movement is neither stored nor sent anywhere.

## What has been tested?

**In the real simulator**, with the A32NX and three monitors: window frames, rain, wipers, ice, night, seats, cabin windows and the weather page.

**Only with simulated data:** flight search, landing analysis, taxi charts, preparing the cockpit at one tap, and Wingman AI.

**Still open:** head movement, other aircraft, more than three monitors, and projectors.

Feedback on these is very welcome. The full [manual](LIESMICH.md) is in German for now.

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
| [NoSleep.js](https://github.com/richtr/NoSleep.js) by Rich Tibbett | keeping the tablet screen on |

Thanks also to everyone working on Go and the libraries inside HomePit. They are listed with their licences in [LIZENZEN-DRITTER.txt](LIZENZEN-DRITTER.txt). None of these projects has reviewed or officially endorses HomePit.

## Licence

HomePit's source code is licensed under [GPL-3.0](LICENSE). Some content is not: the lettering of the overhead panel and four pictures come from the A32NX by **FlyByWire Simulations** ([CC BY-NC 4.0](https://creativecommons.org/licenses/by-nc/4.0/), modified). HomePit may therefore not be sold in this form. All details are in [LIZENZEN-DRITTER.txt](LIZENZEN-DRITTER.txt).

Microsoft Flight Simulator © Microsoft Corporation. HomePit was created under Microsoft's ["Game Content Usage Rules"](https://www.xbox.com/en-US/developers/rules) using assets from Microsoft Flight Simulator, and it is not endorsed by or affiliated with Microsoft.

HomePit is not an official product of FlyByWire Simulations, Microsoft, Asobo Studio or Airbus. For simulation only, not for real flying.
