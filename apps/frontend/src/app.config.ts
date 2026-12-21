export default defineAppConfig({
    pages: [
        'pages/index/index',
        'pages/profile/index',
        'pages/knowledge/index',
        'pages/quiz/index',
        'pages/report/index',
        'pages/history-detail/index'
    ],
    window: {
        navigationBarTitleText: 'Wood Learn',
        navigationBarTextStyle: 'black',
        navigationBarBackgroundColor: '#ffffff',
        backgroundColor: '#f6f4ef'
    },
    tabBar: {
        color: '#9b7d60',
        selectedColor: '#df5f1f',
        backgroundColor: '#fffbf8',
        borderStyle: 'white',
        list: [
            {
                pagePath: 'pages/index/index',
                text: '闯关',
                iconPath: 'assets/tab-home.png',
                selectedIconPath: 'assets/tab-home-active.png'
            },
            {
                pagePath: 'pages/profile/index',
                text: '我的',
                iconPath: 'assets/tab-me.png',
                selectedIconPath: 'assets/tab-me-active.png'
            }
        ]
    }
});
