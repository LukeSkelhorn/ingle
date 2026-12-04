# Changelog

All notable changes to Ingle (called Domus before v0.2.0) are listed here. The format follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and versions follow [Semantic Versioning](https://semver.org/). Before v1.0.0, a minor version (v0.2.0) may include breaking changes; they're called out under **Upgrade notes**.

Each release's section is also its GitHub release notes (`task release:notes`).

## [Unreleased]

## [v0.5.2] - 2026-12-04

### Added

- **Repeat a chore every few days, weeks or months.** In a chore's **When**, Daily, Weekly and Monthly ask "Every how many…?", so a chore can be every 4 weeks on a Saturday, every other day, or every 3 months. **Every 2 weeks** is now Weekly with 2, and chores already set to it carry on as they were. ([DOM-216](https://linear.app/skeltech/issue/DOM-216))
- **Monthly on a day of the week.** Monthly can be on a date, as before, or on the first, second, third, fourth or last of a weekday, such as the first Saturday of the month. Admin › Chores and the calendar say "Monthly, first Saturday". ([DOM-216](https://linear.app/skeltech/issue/DOM-216))
- **For developers:** `board.Recurrence` has `Interval`, `Nth` and `Weekday`. The zero values keep the old meaning.
- **Put chores, people and rewards in the order you choose.** In **Admin › People**, **Chores** and **Rewards**, drag the handle beside each one, or use its up and down buttons (they work with a keyboard, and without JavaScript). The board follows: people's columns, the chores in each column and in Up for grabs, and the rewards in someone's sheet. Chores due by a set time still come in time order, ahead of the rest. On a person's chores in Admin, moving them changes only their places between them. New ones go at the end, and so does anything restored from the archive. Reordering is off while Chores is sorted by points or money.
- **An off-site copy of your photos with Ingle Cloud.** With an Ingle Cloud plan, set `INGLE_CLOUD_KEY` (your licence key) and `INGLE_CLOUD_PHOTOS_KEY` (`openssl rand -base64 32`), and your server keeps an encrypted copy of its screensaver photos and people's pictures with us, up to 2.5 GB. They're encrypted on your server before they leave it, so only your photos key can open them. If the server is lost, `ingle cloud-photos restore` on a new one puts them back. See the README's **An off-site copy of your photos**.
- **For developers: reordering in the `app/board` package.** `Service.ReorderChores`, `ReorderPeople` and `ReorderRewards` take IDs in their new order. The ones listed swap into the places they hold between them, and any left out stay put, so a part of a list can be reordered alone. Each ID must be an active item of the household, or it's `board.ErrNotFound`, and listed once, or it's `board.ErrRepeated`. They're for adults only, refused while the household is read-only, and tell the board's subscribers. `Chores`, `People`, `Rewards` and the board list things in that order.

### Changed

- **Admin's Chores list is in board order** by default, not by name. Its **Sort** menu says **Board order** instead of **Name**.
- **Tidier Devices.** In **Admin › Devices**, **Sign out** and **Remove** are in a **⋯** menu at the top right of each phone, computer and display, so the button no longer squashes up beside long text. Signed-in phones and computers say what they are, such as "Safari on iPhone" or "Chrome on Windows", instead of the browser's whole User-Agent (still there if you hover over it), and **This device** sits beside the name.

### Upgrade notes

- This release has a database migration. Chores, people and rewards keep the order they have today: chores by name, people by their old **Order on the board** number and then name, and rewards by cost and then name. That number field is gone from a person's page.
- For developers: `board.PersonInput` (`household.PersonInput`) no longer has `SortOrder`. Use `ReorderPeople`.

## [v0.5.1] - 2026-11-29

### Added

- **For developers: acting as an adult another service has signed in.** `Helpers.ActAs(r, household, person)` returns the request as that adult would send it, signed in, for a request a program has checked some other way, such as an app's API with a token. It replaces whatever the request's cookies said, so `Helpers.Actor`, `Helpers.Board()`, `app.AdultOf`, `app.HouseholdOf`, `Options.HouseholdState` and `Options.Restrict` all see that adult, and the database only their household. Nothing is stored, and anyone but an active adult of that household is `app.ErrNotAdult`. `Options.SignedOutElsewhere` runs after an adult taps **Sign me out everywhere else** in Admin › Devices, so the program can end sign-ins it keeps itself. Nothing changes for people running Ingle.

### Changed

- **Admin's getting-started steps are buttons.** "Add your family" and "Set up the wall display" on Admin's home page are now buttons in their own boxes, with why beside each, so they're easier to spot and to tap.

## [v0.5.0] - 2026-11-28

### Added

- **For developers: the board's actions in the `app/board` package.** `Helpers.Board()` gives another front end, such as an app's API, the same actions the board and Admin use: reading the board, ticking off chores, approvals, rewards, money, locking the displays, and managing chores, people and rewards. `Helpers.Actor(r)` says who is acting. The package checks permissions and PINs itself, and returns typed errors for each refusal. The web board and Admin now act through it too. Nothing changes for people running Ingle. ([DOM-153](https://linear.app/skeltech/issue/DOM-153))

## [v0.4.8] - 2026-11-24

### Changed

- **Admin's longer pages are in sections.** Settings has a card each for the household, the wall displays, locking the displays and history. A person's page splits into **About them** and **On the board**, and a chore into **The chore**, **Who**, **When** and **Points and money**. Each still saves with one button, at the bottom. Admin's home fits all its counts on one row. First-time set-up is in cards too: **Your household**, **You**, **Signing in** and **This device**. The PIN is chosen in a pop-up, from a **Set a PIN** button, and every password box has an eye to show what you've typed.

- **Displays update themselves when idle.** After you upgrade Ingle, a wall display switches to the new version the next time its screensaver comes on, so it never reloads under someone's finger. With no screensaver, it waits until nobody has touched it for 10 minutes. ([DOM-96](https://linear.app/skeltech/issue/DOM-96))

## [v0.4.7] - 2026-11-17

### Added

- **Getting started.** Admin's home now suggests what to do next. While you're the only person in the household, it says **Add your family**. Until there's a household display, it says **Set up the wall display**, which takes you to Admin › Devices. Each suggestion goes once it's done.

### Changed

- **Press and hold works without signing in.** On a household display, press and hold a child's chore to do it for them even when nobody has unlocked admin. Tap your face, then enter your PIN; with one grown-up it goes straight to the PIN. If a grown-up is already signed in, there's no PIN to enter. ([DOM-138](https://linear.app/skeltech/issue/DOM-138))

### Fixed

- **Up for grabs:** an overdue chore left over after the chore was changed to someone specific can be picked again. Tapping it opens "Who's doing this?" instead of showing "Choose who did it." ([DOM-137](https://linear.app/skeltech/issue/DOM-137))

## [v0.4.5] - 2026-11-16

### Added

- **Countdowns in the calendar.** Countdowns and birthdays show in the board calendar on their day, like "🎂 Sam's birthday (turns 9)", in the colour of the person they're for. Tap one to open the Countdowns view. Choosing a person in the calendar keeps their countdowns and the ones that aren't for anyone. ([DOM-134](https://linear.app/skeltech/issue/DOM-134))

## [v0.4.4] - 2026-11-16

### Added

- **Countdowns.** Count down the days to birthdays, holidays and big days. It's a new module, on by default.
  - **On the board:** a strip above the columns shows the next three, e.g. "🏖️ Holiday to Spain · 3 days". Tap it, or swipe past the calendar, for the **Countdowns** view with all of them. The screensaver shows the soonest.
  - **Admin › Countdowns:** add a countdown with a name, an emoji, a day and, optionally, who it's for: tap one or more people's faces, and their pictures show on it. Tick **Every year** for days like Christmas or an anniversary. Otherwise it goes once the day has been.
  - **Birthdays:** Admin › People has an optional **Birthday**. It counts down every year without adding a countdown. With the year, it says how old they're turning.
  - **Kids can add their own:** tick **Can add countdowns** for a child in Admin › People. They tap **+ Add a countdown** on a household display, choose themselves and type their PIN. They can change or delete only the ones they added. ([DOM-112](https://linear.app/skeltech/issue/DOM-112))

### Changed

- **Saving goals say what's left.** The goal under a child's name, and the Saving for box in My money, now say how much is left to save ("40 pts to go") instead of "60 of 100 pts". The bar still shows how far along they are. ([DOM-113](https://linear.app/skeltech/issue/DOM-113))

## [v0.4.3] - 2026-11-16

### Added

- **Clear out old history.** Admin › Settings has **Keep history**: **Everything** (the default), **24 months** or **12 months**. Each night, straight after the backup, Ingle clears out anything older than that, so a backup from before the clear-out still has the full history. Choosing a shorter time asks first.
  - **Points and money don't change.** Each person's older lines are added up into one **Brought forward** line at the bottom of My money's history.
  - **Cleared out:** chores ticked off, past chore copies, reward claims and bank requests that have been decided, and activity-feed lines.
  - **Always kept:** claims, bank requests and chores still waiting for a grown-up; interest and matching lines, so "Interest so far" and goal matching stay right; chores, rewards, people and settings.
  - **Backups off:** on SQLite with `INGLE_BACKUP_KEEP=0` nothing is cleared, and the setting says so. On Postgres it runs at `INGLE_BACKUP_AT`, and the database's own backups keep the full history. ([DOM-64](https://linear.app/skeltech/issue/DOM-64))

### Changed

- **The board says what's left.** Each column now says "2 left today" instead of "1 of 3 done today", and still "All done today 🎉" at the end. A chore waiting for a grown-up to check counts as done. The screensaver says "2 left" in the same way. A goal now says how much is still needed, e.g. "40 pts to go", "£1.50 to go", or "40 pts and £1.50 to go" when it costs both. This shows on the goal, on the person's own page, and after their balance under their name. It doesn't show once they have enough, or while a claim is waiting. ([DOM-127](https://linear.app/skeltech/issue/DOM-127))
- **The unlock code and PINs are set in a popup.** Admin › Settings › **Household unlock code** now says whether a code is set ("Code is set ✓"), with **Change code** and **Remove**, or **Set a code** when there isn't one. The keypad only shows in the popup. **Remove** asks first and says what removing it means. A person's **PIN** in Admin › People works the same way. Closing a popup changes nothing. ([DOM-128](https://linear.app/skeltech/issue/DOM-128))
- **A shorter admin bar.** The bar now keeps the pages you use all the time: **People**, **Chores**, **Completions** and **Rewards**. The rest are in a new **⚙ Settings** menu: Settings, Bank, Photos, Calendars, Devices and Modules. As before, a page only shows when its module is on. When you're on one of those pages, ⚙ Settings shows as the current section. On phones the button is just ⚙, so the bar fits on one line and Board and Sign out stay on screen. ([DOM-129](https://linear.app/skeltech/issue/DOM-129))

## [v0.4.2] - 2026-11-15

### Added

- **Choose who a reward is for.** Admin › Rewards has **Who's it for?**: **Everyone**, the default, which includes people added later, or **Choose people**. Each person's sheet only shows the rewards they can have, and they can only claim or save for those. Admin › People's **Saving for** works the same way. Adults don't have money, so a reward that costs money is only for children. Taking someone off a reward removes their goal for it, but a claim they've already made still waits for an adult. The Rewards list shows who each reward is for. Existing rewards stay for everyone. ([DOM-61](https://linear.app/skeltech/issue/DOM-61))
- **An adult can do a child's chore and get the points.** When a child is ill, away or busy, press and hold their chore on the board and choose **I did it**. The adult gets their points for it, with no money. The child gets nothing for it, but the chore is ticked off on their column and counts towards their "All done today". It needs an adult signed in on their phone, or unlocked on the wall display. With more than one adult, the sheet asks **Who did it?**, starting on whoever unlocked it, so Mum can unlock the wall and credit Dad. A chore that needs checking doesn't wait, because an adult did it. Undo works as usual. Admin › Completions shows "Done by Mum for Alfie", and the adult's history says who it was for. ([DOM-67](https://linear.app/skeltech/issue/DOM-67), [DOM-125](https://linear.app/skeltech/issue/DOM-125))
- **Bank of Mum and Dad: monthly interest.** Admin › Settings › **Bank of Mum and Dad** pays children interest on what they keep in Ingle. It's off to start with.
  - **Rate:** a % a month, which the setting also shows as about a % a year.
  - **What earns it:** money, points, or both.
  - **Cap:** an optional most-per-month for money and for points.
  - **When:** interest is paid on the 1st, on the lowest balance each child had during the month, so spending early in the month counts against it. Fractions of a penny or point carry over to the next month.
  - **History:** each payment reads "Interest from the Bank of Mum and Dad".
  - **My money:** shows the interest so far and "If you keep saving…" what the balance will be in a year.
  - **Who:** every child earns it, unless **Earns interest** is unticked on their page in Admin › People. Adults never earn interest.
  - **Downtime:** if Ingle was off on the 1st, it catches up when it starts.

  ([DOM-99](https://linear.app/skeltech/issue/DOM-99))
- **Match savings towards a goal.** On a child's page in Admin › People, **Match savings** adds a bit extra whenever they earn from chores while saving for a goal. It's off to start with.
  - **Rate:** for example "Add 10p for every £1 they earn" and "Add 1 point for every 10 points". Either can be left blank. Each chore is matched in proportion, rounded down.
  - **Limit:** an optional most, all told, for money and for points.
  - **Up to the goal:** matching stops once they have enough for the goal, and never takes them past it. Nothing is matched while a claim is waiting.
  - **What the child sees:** their goal shows "Mum adds 10p for every £1 you earn", and the matched part of the bar in a lighter, striped shade. Their history reads "Matched by Mum".
  - **Taking it back:** if they change or remove their goal without claiming it, what was matched towards it is taken back, but never more than they have. Undoing or reversing a chore takes its match back too. They keep it if they claim the reward, or if an adult archives the reward. Anything taken back no longer counts towards the limit.
  - **Only chores count:** interest, adjustments and bank moves aren't matched. Adults are never matched.

  ([DOM-100](https://linear.app/skeltech/issue/DOM-100))

### Changed

- **Adults earn points only, not money.** Every chore now has **Adults' points**, which adults get with no money, whoever the chore is for. Before, only "Each of these people" chores had them. Children still get the chore's points and pocket money. In Admin › Chores, a chore for one adult shows only Adults' points, a chore for one child shows only Points and Pocket money, and everything else shows all three. The board shows each person what they'd earn, including in the Up for grabs picker. Adults no longer have a money balance, and Move to bank is only for children. Money adults earned before stays in their history. ([DOM-60](https://linear.app/skeltech/issue/DOM-60))

### Upgrade notes

- Existing chores start with Adults' points equal to their points, so adults keep earning the same points, just without the money.

## [v0.4.1] - 2026-11-13

### Added

- **Filter the board calendar.** Each person with a calendar of their own has a button on the board calendar. Tap it to see just their events, the family's events and holidays, and, with chores on, their chores and those up for grabs. Tap it again to see everyone. The new **Calendars** button hides calendars you don't want on the wall, like a work calendar. Filters go when the calendar returns to the chores after being left alone, or when the page reloads. Each event now says which calendar it's from, and tapping it shows when and where it is, its calendar, and whose it is. ([DOM-56](https://linear.app/skeltech/issue/DOM-56))
- **Whose calendar it is.** In Admin › Calendars, a calendar can belong to one person (say, Dad's work calendar) or to the family. The family is the default, and existing calendars start as the family's. A person's events show in their colour, with their picture, on the board calendar and the screensaver. Each calendar now has **Edit**, to change its name and whose it is. Archiving someone makes their calendars the family's. ([DOM-54](https://linear.app/skeltech/issue/DOM-54))
- **Holiday mode.** Admin › Settings › Holiday mode pauses chores while you're away. Add a holiday with its first and last days, for everyone or for one person (say, a child at camp). Leave the first day as today to start it now, and **End now** finishes it early. While it's on, no chores come due and nothing shows as missed or overdue. Anything already overdue when it starts is cleared, so chores start again fresh the morning after. The board shows "🏖️ On holiday until Sunday", or "Away until Sunday" in one person's column, and the calendar marks the days. When one person's away, the others carry on with chores they share and anything up for grabs, and a chore they'd claimed goes back up for grabs. Rewards, goals and money still work. ([DOM-98](https://linear.app/skeltech/issue/DOM-98))
- **Download or delete your household's data.** Admin › Settings › Your household's data downloads everything Ingle holds for your household as a zip: people, chores, points and money, rewards, calendars, settings, photos and pictures. Passwords, PINs and sign-in codes aren't included. You can also delete the household and everything in it, after typing its name to confirm. Self-hosted Ingle then starts again at first-run setup. ([DOM-70](https://linear.app/skeltech/issue/DOM-70))
- **For developers: Postgres.** Set `INGLE_DATABASE_URL` to a `postgres://` URL to run Ingle on Postgres instead of SQLite. This is for Hosted; self-hosted Ingle stays on SQLite and nothing changes for it. Both use the same queries, and each database has its own migrations. Nightly backups are SQLite only, so use the Postgres service's own backups. `task pg:up` starts a local Postgres and `task test:pg` runs the tests on it. ([DOM-70](https://linear.app/skeltech/issue/DOM-70))
- **For developers: households kept apart by the database.** On Postgres, every table has row-level security, so each request and background job can only see and change its own household's rows. A query that forgets to filter by household returns nothing, not another family's data. Run the app as a role that can't bypass it, with the owner set in `INGLE_DATABASE_MIGRATE_URL` for migrations. Self-hosted SQLite is unchanged. ([DOM-70](https://linear.app/skeltech/issue/DOM-70))
- **Encrypted calendar links.** Set `INGLE_MASTER_KEY` (make one with `openssl rand -base64 32`) and calendar links, which have a private key in them, are stored encrypted, with a separate key for each household. Links you've already added are encrypted on the next refresh. Keep the master key somewhere other than the database and its backups. It's optional for self-hosted Ingle and required with Postgres. ([DOM-70](https://linear.app/skeltech/issue/DOM-70))

### Changed

- **The board calendar shows what's on.** It now shows calendar events and holidays without the chores, which already have their own view. Turn on **Show chores on the calendar** in Admin › Settings to show them by default. Anyone at the board can turn chores on or off with the calendar's new **Chores** button. It goes back to the setting when the calendar returns to the chores after being left alone, or when the page reloads. The screensaver and the locked screen are unchanged. ([DOM-55](https://linear.app/skeltech/issue/DOM-55))
- **For developers: one server, many households.** The server now works out the household for each request instead of using one fixed household, so a program built on the core can serve many households from one process. A request's household comes from a new resolver hook, or else from its display or session. A display or session from another household is signed out, and the right password for another household doesn't sign in. First-run setup, module background jobs (calendar refresh, photo rescan) and the dates shown on pages all follow the request's household too. Self-hosted Ingle still has one household and works as before. ([DOM-69](https://linear.app/skeltech/issue/DOM-69))
- **For developers: hooks in the `app` package.** `app.Options` gains several hooks, and none of them changes anything for people running Ingle. ([DOM-69](https://linear.app/skeltech/issue/DOM-69))
  - `ResolveHousehold` serves many households from one server. No household is made at startup, and the background jobs run for every household.
  - `Routes` adds your own pages behind Ingle's sign-in, with `Helpers.RequireAdmin`.
  - `AdminLinks` adds links to the Admin bar.
  - `PhotoBlobs` stores uploaded photos somewhere other than the data folder.
  - `Jobs: app.JobsElsewhere` moves the background jobs to a separate process running `app.RunJobs`.
- **For developers: another service can sign adults in.** `app.Options.SignIn` hands adults' sign-in to another service, as Hosted will do with WorkOS. Once that service confirms who someone is, `Helpers.StartSession` starts their Ingle session. It only works for an active adult of that household. With `SignIn` set, a few things change. Nothing changes for self-hosted Ingle, and PINs and household displays work as before. ([DOM-104](https://linear.app/skeltech/issue/DOM-104))
  - `/signin` goes to the service's page instead of Ingle's email and password form.
  - There's no first-run setup.
  - Admin › People shows no email or password for adults.
  - Signing out also runs `OnSignOut`, which can end the other service's session.
  - `SessionIdle` sets how long a session lasts without use.

### Fixed

- **Setting a PIN on a tablet:** setting a PIN or the household code brought up the tablet's full keyboard, and you could type letters into the box. They're now typed twice on Ingle's own number keypad, the one used to unlock, with a **Show digits** button to check what you typed. This covers Admin › People › PIN (adults' and kids'), Admin › Settings › Household unlock code and the PIN in first-run setup. First-run setup now asks for the PIN twice too. ([DOM-63](https://linear.app/skeltech/issue/DOM-63))
- **Easier-to-read blue:** links, primary buttons and other blue text were too light to read easily. Links and the current Admin page now use a darker blue in light mode. Primary buttons, selected options (such as Child or Adult, and the lock weekdays), the keypad's → key, the calendar's today number and the chores count use it in both modes. They now meet the WCAG AA contrast for text, and match the website. ([DOM-66](https://linear.app/skeltech/issue/DOM-66))
- **Signing out idle displays:** with more than one household in a database, the hourly clean-up of expired sign-ins used one household's admin timeout for every household's displays. Each household now uses its own. Self-hosted Ingle has a single household, so it was never affected. ([DOM-69](https://linear.app/skeltech/issue/DOM-69))

## [v0.3.2] - 2026-11-10

### Added

- **For developers: a public `app` package.** `github.com/lukeskelhorn/ingle/app` starts an Ingle server (`app.Run`), checks one (`app.Healthcheck`) and writes a backup (`app.Backup`), configured by the same `INGLE_*` settings. `cmd/ingle` is now a thin wrapper around it, so other Go programs can run Ingle by importing the core as a module. Nothing changes for people running Ingle. ([DOM-58](https://linear.app/skeltech/issue/DOM-58))

## [v0.3.1] - 2026-11-09

### Fixed

- **Choosing modules:** the card on Admin home that asks you to choose your modules now names all of them, including **My money**. It used to list only calendar, photos and rewards. ([DOM-68](https://linear.app/skeltech/issue/DOM-68))

## [v0.3.0] - 2026-11-09

Kids' money: each child gets their own PIN and a private My money on the wall, can ask for money to go to their real bank, and you can switch whole features on or off.

### Added

- **Modules:** switch whole features off in the new **Admin › Modules**: **Calendar** (feeds and their events), **Photos** (the screensaver slideshow) and **Rewards** (rewards, claims and savings goals). A module that's off disappears everywhere: its admin pages and links, its parts of the board and its background jobs. Its data is kept, so switching it back on brings everything back, waiting reward claims included. With Calendar off, the board calendar still shows chores; with Photos off, the screensaver and locked screen show the clock, events and chores without photos; with Rewards off, points still work. A new household starts with all three on. ([DOM-26](https://linear.app/skeltech/issue/DOM-26))
- **Kid PINs and My money:** children can have their own PIN now. In **Admin › People**, set a 4 to 6 digit PIN for a child; they can type it in themselves while you watch. On a household display, a person's sheet has a **🔒 My money** button that asks for their PIN on the usual keypad and then shows their balance. A child's PIN opens only their own money: it never opens admin, unlocks the displays or opens anyone else's. An adult's PIN opens their own My money too, and still unlocks admin as before. Wrong PINs are limited as for adults (5 tries, then a 5-minute wait), and it doesn't open while the displays are locked. It's a new module, **My money**, so it can be switched off in **Admin › Modules**. ([DOM-20](https://linear.app/skeltech/issue/DOM-20))
- **My money shows everything:** after the PIN, My money shows the balance big, this week's earnings, what they're saving for (with a progress bar and how much more they need) and their history, newest first: chores earned, rewards bought, points given or taken away with the reason, and reward claims still waiting for a grown-up. It shows the last 30 days, and **Show more** goes further back. It closes by itself after a minute without a tap, when the screensaver starts or when the displays lock, and after 10 minutes it asks for the PIN again however much it's used. A grown-up signed in on a phone sees anyone's My money without their PIN, from the board or from **Admin › People › My money**. On a household display everyone types their own PIN, even with admin unlocked. ([DOM-21](https://linear.app/skeltech/issue/DOM-21))
- **Ask to move money to my bank:** in My money, a child taps **🏦 Ask to move to my bank**, picks an amount with big − and + buttons (50p at a time, or **All of it**) and checks it before it's sent. It then shows as "Waiting for a grown-up", and that money is held so it can't be spent on a reward too; they can cancel it while it waits. Adults see requests in the new **Admin › Bank**, with a tile on Admin home. Ingle never moves real money: send it in your banking app, then tap **I've sent it** and it comes off their balance, showing in their history as "£5.00 moved to your bank". Or decline it with a reason, which they see in My money for a week. Adults can also record a move themselves from **Admin › People** (**Move to bank**, an amount or all of it), for example to pay everything out at the end of the month. Each step shows in Admin home's activity, e.g. "Thomas asked to move £5.00 to their bank". ([DOM-22](https://linear.app/skeltech/issue/DOM-22))
- **Bank balance:** in **Admin › People**, a child's new **Bank balance** section holds what's in their real bank: an account name (e.g. "Monzo") and the balance, with **Update** recording when it was checked. They see it in My money as "In my bank: £23.40 · updated 2 days ago"; it isn't shown anywhere else, and not at all until it's set up. Money moved to the bank from Ingle is added on automatically. Once nobody has updated it for 14 days, Admin home says "Check Thomas's bank balance". ([DOM-23](https://linear.app/skeltech/issue/DOM-23))

### Changed

- **My money at the top:** on a person's sheet, **🔒 My money** is now next to their name instead of below the rewards, and tapping their balance opens it too. ([DOM-62](https://linear.app/skeltech/issue/DOM-62))
- **My money shows a chore's time:** in My money's history, a timed chore shows which time it was for, as Admin › Completions does: "Brush teeth · 19:30". A chore done twice a day no longer shows as two lines with the same name. ([DOM-57](https://linear.app/skeltech/issue/DOM-57))

### Upgrade notes

- This release has database migrations (new tables for modules, bank requests and bank balances). Ingle takes care of them on start. Nothing changes after upgrading: every module stays on, and **Admin** asks you to choose your modules until you save **Admin › Modules** once.
- **My money** is on after upgrading. Changing a child to an adult in **Admin › People** removes their PIN, so it never starts unlocking admin; set them a new one.

## [v0.2.6] - 2026-11-08

Give or take points straight from the People list.

### Added

- **⋯ menu on Admin › People:** each person has a ⋯ menu with **Give points**, **Take points away** and **Edit**. Give and Take open the usual Adjust points form (how many and a reason) in a pop-up, so you don't have to open each person. After saving you're back on the list, with **Undo**. ([DOM-53](https://linear.app/skeltech/issue/DOM-53))
- **Balances on Admin › People:** each person's points, and money when they have some, show on their row.

## [v0.2.5] - 2026-11-08

More room for everyone's chores: Up for grabs moves into a pop-up.

### Changed

- **Up for grabs** is now a button next to the household name, with how many chores are up for grabs (red when one is overdue). Tap it to see them; tapping a chore asks **Who's doing this?** as before, and **Back** returns to the list. The button hides when nothing is up for grabs, so the person columns get the whole board. ([DOM-51](https://linear.app/skeltech/issue/DOM-51))

## [v0.2.4] - 2026-11-07

One chore for everyone: each person ticks off their own.

### Added

- **Each of these people:** for chores everyone does, like **Brush teeth**, **Make bed** or **Exercise**. In **Admin › Chores**, **Who does it?** has a new option, **Each of these people**: choose **Everyone** (anyone added to the household later gets it too) or tick who. Each of them gets their own card in their column and ticks it off themselves; one person doing theirs doesn't tick it off for anyone else. Kids earn the chore's points and pocket money; adults earn its **Adults' points** and no money. Times, Show it, Only on the day, approval, the calendar and Admin › Completions all work per person. One chore replaces the separate copies you had for each person: set it up, then archive the old ones. ([DOM-50](https://linear.app/skeltech/issue/DOM-50))

### Upgrade notes

- This release has a database migration (chores get the new option, and each day's chores can have a copy per person). Ingle takes care of it on start. To go back to v0.2.3 afterwards, restore the backup taken before upgrading.

## [v0.2.3] - 2026-11-07

Timed chores: several times a day, and only on the board when they're near.

### Added

- **Several times a day:** a chore's **Done by** can have up to 6 times (**+ Another time** in **Admin › Chores**), e.g. **Brush teeth** at 07:30 and 19:30. Each time is its own card on the board and its own entry in the calendar, done, claimed, missed and checked separately, and each earns the chore's points. Admin › Completions and done cards show which one it was ("Brush teeth · 19:30"). A chore done on any one of its days keeps a single time. ([DOM-45](https://linear.app/skeltech/issue/DOM-45))
- **Show it on the board:** a timed chore can stay off the board until **2 hours**, **1 hour** or **30 minutes** before each of its times, so the evening one isn't there at breakfast. New chores start at 1 hour before; **All day** works as before. Displays update by themselves when it appears. After its time it stays on as late as before (or comes off, with **Only on the day**). ([DOM-45](https://linear.app/skeltech/issue/DOM-45))

### Upgrade notes

- This release has a database migration (chore times move to a list, and each day's chores get their own time). Ingle takes care of it on start, and existing chores keep their time and still show all day. To go back to v0.2.2 afterwards, restore the backup taken before upgrading.

## [v0.2.2] - 2026-11-07

Give a bonus, or take points away.

### Added

- **Adjust points:** in **Admin › People**, each person has a **Points** section. Choose **Take away** or **Give**, tap 1, 2, 5 or 10 (or **Other** for any amount up to 1,000) and say why, e.g. "Hit his sister. We don't hurt people." The reason is required, and ones used before are suggested. **Undo** takes it back for 10 minutes. Points can go below zero, so a balance can read "−5 pts" until they earn it back; points held for a waiting reward claim stay held. The person's sheet on the board lists their recent points changes with the reasons, "This week" counts them, and the person's admin page shows the last 30 days with who made each one. Points only: money isn't changed here. ([DOM-43](https://linear.app/skeltech/issue/DOM-43))

### Upgrade notes

- This release has a database migration (the points history gets a new kind of entry). Ingle takes care of it on start. To go back to v0.2.1 afterwards, restore the backup taken before upgrading.

## [v0.2.1] - 2026-11-06

A small update to the Missed list.

### Added

- **Dismiss missed chores:** in **Admin › Completions**, each chore under **Missed** has a **×** to take it off the list, and **Dismiss all** clears the lot after asking first. They stay missed, so no points are given and the calendar still shows them as missed. **Undo** brings them straight back. ([DOM-42](https://linear.app/skeltech/issue/DOM-42))

## [v0.2.0] - 2026-11-06

### Added

- **Person sheet:** tap someone's avatar or name on the board to see their balance, what they've earned this week, and the rewards, with the ones they can afford highlighted and how much more they need for the rest. It updates live and never shows on a locked display. ([DOM-9](https://linear.app/skeltech/issue/DOM-9))
- **Claim rewards:** on their sheet, a child taps **Claim** on a reward they can afford. The points are held straight away, so their balance shows what's left plus "(30 pts held)", and their column shows "🎁 1 waiting". An adult approves or declines it from the sheet (with admin unlocked) or in **Admin › Completions** under "Rewards waiting". Approving spends the points, and declining or the child cancelling frees them again. If an adult is already signed in or unlocked, a claim is approved straight away. The activity feed names the reward ("Alfie claimed Screen time"). ([DOM-10](https://linear.app/skeltech/issue/DOM-10))
- **Save for a reward:** each person can pick one reward to save for, with **Save for this** on their sheet or **Saving for** in **Admin › People**. Their column then shows it under their balance with its emoji and a progress bar, e.g. "🧱 Lego set · 60 of 100 pts". For a reward that costs points and money, the bar follows whichever is further off. When they can afford it, a small celebration plays once on each display and **Claim** appears on the goal. The goal clears once the claim is approved, or quietly if the reward is archived. Rewards can now have an emoji, picked in **Admin › Rewards**. ([DOM-11](https://linear.app/skeltech/issue/DOM-11))
- **Chore emoji:** chores can have an emoji, shown large on the card before the title: in columns, in Up for grabs, on done chores and in the board's sheets. Pick one from a grid in **Admin › Chores** or type any emoji. As you type the title, Ingle suggests one ("Feed the dog" → 🐶) to accept with a tap. Rewards get the same picker, so their emoji can be typed and suggested too. ([DOM-12](https://linear.app/skeltech/issue/DOM-12), [DOM-13](https://linear.app/skeltech/issue/DOM-13))
- **Picture cards:** a setting for each child in **Admin › People**. Their column shows big emoji tiles, two across, with a small title and a tick in the corner, for children who can't read yet. A chore without an emoji uses one suggested from its title, or ⭐. Other columns don't change. ([DOM-12](https://linear.app/skeltech/issue/DOM-12))
- **Calendar view:** swipe left across the board, or tap **Calendar** under the household name, to see the family's calendar events and chores together. The week view has a column per day: all-day events at the top, then events and chores in time order. Chores are coloured by person, show their emoji, and shared ones are marked **Up for grabs**. Past days show done chores with a ✓ and who did them, and missed ones faded. **Month** shows a grid with up to 3 things a day, and tapping a day lists the rest. Go back up to 4 weeks or ahead up to 3 months; chores beyond the next two weeks are worked out from their schedule. It's read-only: tapping a chore shows its details, and chores are only ticked off from the chores view. On a phone the week is a list of days. It updates live and never shows on a locked display. On a display it returns to the chores after 2 minutes untouched, which can be changed in **Admin › Settings**. ([DOM-14](https://linear.app/skeltech/issue/DOM-14))
- **Admin chores list:** chips above the list show **Everyone**, each person, or **Up for grabs**, and a menu sorts by name, points (high to low) or money (high to low). The heading counts what matches, e.g. "Chores · 6 for Alfie". The choice is kept in the address, so going back from a chore, adding one or archiving one returns to the same list. A person with no chores gets an **Add a chore for Alfie** button that picks them for you. On phones the chips scroll sideways. ([DOM-31](https://linear.app/skeltech/issue/DOM-31))
- **Flexible-day chores:** a weekly, fortnightly or weekday chore can be due on **Any one of these days**, chosen in **Admin › Chores**. "Hoover the stairs, Tue or Thu" is then one chore a week: it shows on each of its days, labelled "Today or Thu", and once someone does it, it's gone for the rest of the week. On its last day it says **Last chance**; if it's missed, it's overdue until the next week's days come round. Points and money are earned once a week, **Undo** brings it back for the days left, and a claimed shared chore stays claimed across its days. Weeks run Monday to Sunday, so a Sat-or-Sun chore is one weekend. The calendar shows it on each of its days, marked "Tue or Thu", and only on the day it was done once it's done. ([DOM-32](https://linear.app/skeltech/issue/DOM-32))
- **Shared chores:** in **Admin › Chores**, "Who does it?" has a third choice, **Any of these people**, for jobs that belong to a few people, like "School run" for both adults. The chore shows in each chosen person's column with small avatars of the others, and not in Up for grabs or for anyone else. Whoever ticks it first gets the points (which can be 0 for a reminder) and it's gone from the others' columns; the toast says "Nice one, Luke! Done for everyone." Undo puts it back for all of them. Ticking just one person makes it a normal assigned chore. The calendar shows it once, with everyone's avatars, and the chores list shows them together; filtering by a person includes their shared chores. Archiving someone takes them out of shared chores, and one left with a single person becomes theirs. Works with repeats, due times, approval and flexible days. ([DOM-33](https://linear.app/skeltech/issue/DOM-33))
- **Only on the day chores:** a checkbox in **Admin › Chores** for chores that can't be done late, like putting the bins out. The card says **Today only**, or **Until 07:00** when it has a due time. At that time, or when the day rolls over if it has none, it comes off every open board by itself instead of staying up as Overdue. A late tap from a screen that hadn't caught up gets "Too late for that one.", no points are given, and the calendar shows it as missed. **Admin › Completions** lists the last week's under **Missed**, where an adult can **Mark done** one that was done but never ticked: the points are added straight away, and for Up for grabs or shared chores you pick who did it. A flexible-day chore with this set comes off after its last day. The chores list shows "Only on the day" with the schedule. ([DOM-36](https://linear.app/skeltech/issue/DOM-36))

### Changed

- **Domus is now Ingle.** The app, its pages, the home-screen icon's name, the binary (`ingle`), the Docker image (`ghcr.io/lukeskelhorn/ingle`) and the settings (`INGLE_*`) all use the new name, and the repository moves to [github.com/lukeskelhorn/ingle](https://github.com/lukeskelhorn/ingle). Existing installs carry straight over: see **Upgrade notes**.
- **Board on tablets and wall displays:** the board now fits the screen. The household name, clock and **Up for grabs** stay put, and each person's chores scroll inside their own column, so scrolling Alfie's list doesn't move Isla's. A soft fade at the bottom of a column shows there's more below. A long Up for grabs is capped at about a third of the screen and scrolls too. Each column keeps its place when the board updates, and goes back to the top when the day rolls over. Phones, a phone turned sideways and short windows still scroll the whole page. ([DOM-35](https://linear.app/skeltech/issue/DOM-35))
- **Calendar feeds** now keep events from about 10 weeks back to 14 weeks ahead in memory, instead of the next week, so the board calendar has them to show.

### Fixed

- **Calendar after ticking a chore:** on the display where a chore was just ticked, the calendar kept showing it as not done until something else changed, because a display doesn't get its own live updates. The calendar now re-fetches each time it's opened. ([DOM-32](https://linear.app/skeltech/issue/DOM-32))
- **Stale styles after an update:** a display could keep using the previous version's CSS and JavaScript, for example showing the board's name plates as plain white buttons until it was refreshed. The service worker cached static files under a name that had to be changed by hand. Asset links now carry a hash of the files, and the cache is named after it, so each update replaces them.

### Upgrade notes

- **The rename to Ingle.** Nothing is lost, and no device needs signing in again:
  - Your `DOMUS_*` settings still work when the `INGLE_*` one isn't set. The log lists any you're still using, so you can rename them when it suits you.
  - An existing `domus.db` keeps being used as long as there's no `ingle.db` beside it.
  - New backups are `ingle-….tar.gz`. Older `domus-….tar.gz` ones still count towards the number kept, and restore the same way.
  - Releases also go out as `ghcr.io/lukeskelhorn/domus` until v1.0, so an install that still pulls the old image keeps getting updates.
  - **Docker Compose:** the project and its containers are now called `ingle`, but the volumes keep their old names, so your data and certificates carry over. Stop the old stack before pulling the new files: `docker compose down`, then `git pull` and `docker compose up -d`. See [Upgrading from Domus](https://github.com/lukeskelhorn/ingle/blob/main/deploy/README.md#upgrading-from-domus).
  - Home-screen apps on iPads keep the name Domus until they're removed and added again.

## [v0.1.1] - 2026-11-05

A small update to unlocking the displays.

### Changed

- **Lock the displays:** unlocking a locked display now uses the same screens as unlocking admin: the people grid, then the adult's avatar and the PIN pad. Both show the digits typed so far as dots. The household code is still an option on the locked display. The keypad shows as many dots as the PIN or code has and tries it as soon as the last digit goes in, so there's no need to press →. ([DOM-34](https://linear.app/skeltech/issue/DOM-34))

### Upgrade notes

- A new database migration (`00006_pin_length`) runs automatically when Domus starts. PINs and household codes set before this release show four dots and need → once; after their first successful unlock, the keypad knows their length.

## [v0.1.0] - 2026-11-04

The first release: a family chores board for a wall tablet, ready to run on a home server.

### Added

- **Board:** a column for each person with their points, £ balance and today's progress, plus an "Up for grabs" pool. One tap completes a chore, with an undo toast. Pool chores open a "who's doing this?" sheet to claim or complete. Every open board updates live. ([DOM-3](https://linear.app/skeltech/issue/DOM-3))
- **Admin:** first-run setup; people with emoji or photo avatars; chores (assigned or pooled, repeating, worth points and £); rewards; devices; settings. Adults unlock admin on the wall display with their PIN, or sign in on their own phone with email and password. ([DOM-7](https://linear.app/skeltech/issue/DOM-7))
- **Honour system:** completions count straight away, and adults can reverse a mistake or approve chores that need checking, from the board or Admin › Completions. ([DOM-8](https://linear.app/skeltech/issue/DOM-8))
- **Screensaver:** after a few idle minutes the display shows a photo slideshow, a big clock, today's and tomorrow's calendar events and everyone's progress. Photos come from Admin › Photos or a read-only folder; events from iCal feeds. ([DOM-4](https://linear.app/skeltech/issue/DOM-4))
- **Lock the displays:** a locked display shows only photos and the clock. Lock with the 🔒 button, from a phone, on a weekly schedule or after hours of no use. To unlock, tap, pick who's unlocking and enter their PIN, or use the household code. ([DOM-5](https://linear.app/skeltech/issue/DOM-5))
- **Home-server deploy:** Docker Compose with Caddy for HTTPS, a multi-arch image (amd64 and arm64) on GHCR, a container healthcheck, and nightly backups of the database, photos and avatars (`domus backup` for one now). See the [home-server guide](https://github.com/lukeskelhorn/ingle/blob/main/deploy/README.md). ([DOM-6](https://linear.app/skeltech/issue/DOM-6))
- **Releases:** `domus version`, the version on Admin home and in `/healthz`, this changelog, and `task release`. ([DOM-17](https://linear.app/skeltech/issue/DOM-17))
- Foundations: Go server with SQLite (pure Go, no CGO), migrations applied on start, sqlc queries, local checks with Task and lefthook. ([DOM-1](https://linear.app/skeltech/issue/DOM-1), [DOM-2](https://linear.app/skeltech/issue/DOM-2))

### Upgrade notes

- First release: nothing to upgrade from. New installs start at the setup page.

[Unreleased]: https://github.com/lukeskelhorn/ingle/compare/v0.5.1...HEAD
[v0.5.1]: https://github.com/lukeskelhorn/ingle/compare/v0.5.0...v0.5.1
[v0.5.0]: https://github.com/lukeskelhorn/ingle/compare/v0.4.8...v0.5.0
[v0.4.8]: https://github.com/lukeskelhorn/ingle/compare/v0.4.7...v0.4.8
[v0.2.4]: https://github.com/lukeskelhorn/ingle/compare/v0.2.3...v0.2.4
[v0.2.3]: https://github.com/lukeskelhorn/ingle/compare/v0.2.2...v0.2.3
[v0.2.2]: https://github.com/lukeskelhorn/ingle/compare/v0.2.1...v0.2.2
[v0.2.1]: https://github.com/lukeskelhorn/ingle/compare/v0.2.0...v0.2.1
[v0.2.0]: https://github.com/lukeskelhorn/ingle/compare/v0.1.1...v0.2.0
[v0.1.1]: https://github.com/lukeskelhorn/ingle/compare/v0.1.0...v0.1.1
[v0.1.0]: https://github.com/lukeskelhorn/ingle/releases/tag/v0.1.0
