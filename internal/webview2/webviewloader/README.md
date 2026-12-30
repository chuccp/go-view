# WebView2 runtime loader

This package resolves and calls the Microsoft Edge WebView2 Runtime client already installed on the system. It does not embed, extract, or load a bundled `WebView2Loader.dll`.

Applications still require the Microsoft Edge WebView2 Runtime. A fixed-version runtime can be selected with `WEBVIEW2_BROWSER_EXECUTABLE_FOLDER`.