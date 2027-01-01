# docksee demo: run setup.sh first, as root on a machine you can throw away,
# with docksee in PATH. Then: vhs demo.tape
Output demo.gif
Set Shell bash
Set FontFamily "DejaVu Sans Mono"
Set FontSize 13
Set Width 1070
Set Height 620
Set Padding 18
Set LineHeight 1.25
Set TypingSpeed 60ms
Set Theme { "name": "ttysee", "background": "#0D1420", "foreground": "#E6EBF2", "cursor": "#60A5FA", "selection": "#1A3358", "black": "#0D1420", "red": "#F87171", "green": "#4ADE80", "yellow": "#FBBF24", "blue": "#60A5FA", "magenta": "#C084FC", "cyan": "#60A5FA", "white": "#E6EBF2", "brightBlack": "#7C7C8A", "brightRed": "#F87171", "brightGreen": "#4ADE80", "brightYellow": "#FBBF24", "brightBlue": "#60A5FA", "brightMagenta": "#C084FC", "brightCyan": "#60A5FA", "brightWhite": "#FFFFFF" }

Hide
Type "clear; COLORTERM=truecolor docksee -m"
Enter
Sleep 2s
Show
Sleep 2.5s
Down@900ms 2
Sleep 2s
Type "d"
Sleep 2s
Type@120ms "shop-worker"
Sleep 1s
Enter
Sleep 3s
Enter
Sleep 2.5s
Type "c"
Sleep 2s
Enter
Sleep 2.5s
Type "y"
Sleep 2.5s
Enter
Sleep 3.5s
Screenshot demo.png
Sleep 1s
Type "f"
Sleep 2.5s
Type "f"
Sleep 2s
