import { Button, Text, View } from '@tarojs/components';
import Taro, { useDidShow } from '@tarojs/taro';
import { useRef, useState } from 'react';

import { PageLayout } from '@/components/page_layout';
import { Avatar } from '@/components/avatar';
import { currentUserId } from '@/features/auth/session';
import { useBackendHealth } from '@/features/health/use_backend_health';
import { getProfile, type Profile } from '@/features/profile/api';
import { CreateQuizForm } from '@/features/quiz/create_quiz_form';

import './index.css';

const statusText = {
    checking: '正在检查',
    online: '后端服务已连接',
    failed: '后端服务连接失败'
};

export default function HomePage() {
    const { state, retry } = useBackendHealth();
    const [profile, setProfile] = useState<Profile>();
    const loading = useRef(false);
    const userId = currentUserId();
    const user = profile?.id === userId ? profile : undefined;

    useDidShow(() => {
        if (!currentUserId() || loading.current) {
            return;
        }
        loading.current = true;
        void getProfile()
            .then(setProfile, () => setProfile(undefined))
            .finally(() => {
                loading.current = false;
            });
    });

    return (
        <PageLayout
            header={
                <Button className="sleeve-button min-w-0 home-button" onClick={() => void Taro.switchTab({ url: '/pages/profile/index' })}>
                    <Avatar avatarUrl={user?.avatarUrl} nickname={user?.nickname} small />
                    <Text className="truncate">{user?.nickname || '我的'}</Text>
                    {user ? <Text className="shrink-0 sleeve-data">{user.totalXp} XP</Text> : null}
                    <Text aria-hidden>↗</Text>
                </Button>
            }
        >
            <View className="mx-auto my-4 max-w-128 wide:mx-auto wide:my-12 wide:grid wide:max-w-none wide:grid-cols-[1.15fr_minmax(20rem,1fr)] wide:items-center wide:gap-12 compact:my-2">
                <View
                    className="home-art mx-auto mt-0 mb-4 aspect-10/7 w-[65%] max-w-68 wide:m-0 wide:w-full wide:max-w-none compact:mb-2 compact:max-w-40"
                    aria-hidden
                />
                <CreateQuizForm />
            </View>
            <View className="rule-t-strong sleeve-caption">
                <View className="flex items-center justify-between gap-2">
                    <Text>
                        {state.status === 'failed' ? '× ' : state.status === 'online' ? '✓ ' : ''}
                        {statusText[state.status]}
                    </Text>
                    <Button className="sleeve-button home-button" disabled={state.status === 'checking' || undefined} onClick={retry}>
                        重新检查
                    </Button>
                </View>
                {state.status === 'failed' ? <Text className="block break-all">{state.message}</Text> : null}
                {state.status === 'failed' && state.requestId ? <Text className="block break-all">请求 ID {state.requestId}</Text> : null}
            </View>
        </PageLayout>
    );
}
