export default defineAppConfig({
    pages: [
        'pages/index/index',
        'pages/profile/index',
        'pages/knowledge/index',
        'pages/quiz/index',
        'pages/report/index',
        'pages/history_detail/index'
    ],
    window: {
        navigationBarTitleText: 'Wood Learn',
        navigationBarTextStyle: 'black',
        navigationBarBackgroundColor: '#f6edcf',
        backgroundColor: '#f6edcf'
    },
    tabBar: {
        color: '#161510',
        selectedColor: '#161510',
        backgroundColor: '#f6edcf',
        borderStyle: 'black',
        list: [
            {
                pagePath: 'pages/index/index',
                text: '闯关',
                iconPath: 'assets/tab_home.png',
                selectedIconPath: 'assets/tab_home_active.png'
            },
            {
                pagePath: 'pages/profile/index',
                text: '我的',
                iconPath: 'assets/tab_me.png',
                selectedIconPath: 'assets/tab_me_active.png'
            }
        ]
    }
});
