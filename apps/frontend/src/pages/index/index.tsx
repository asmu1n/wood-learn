import { Button, Text, View } from '@tarojs/components';
import Taro, { useDidShow } from '@tarojs/taro';
import { useRef, useState } from 'react';

import { Avatar } from '@/components/avatar';
import { PageLayout } from '@/components/page-layout';
import { currentUserId } from '@/features/auth/session';
import { useBackendHealth } from '@/features/health/use-backend-health';
import { getProfile, type Profile } from '@/features/profile/api';
import { CreateQuizForm } from '@/features/quiz/create-quiz-form';

import { cn } from '@/lib/cn';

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
        <PageLayout tone="paper">
            <Button
                className="m-0 mb-5 flex w-full items-center justify-between gap-2 rounded-full border border-solid border-line bg-paper px-3 py-2 text-left leading-normal"
                onClick={() => void Taro.switchTab({ url: '/pages/profile/index' })}
            >
                <View className="flex min-w-0 items-center gap-2">
                    <Avatar avatarUrl={user?.avatarUrl} nickname={user?.nickname} small />
                    <Text className="truncate text-sm font-extrabold text-warm-ink">你好，{user?.nickname || '同学'}</Text>
                </View>
                <Text className="shrink-0 rounded-full bg-accent-gradient px-3 py-1 text-xs font-extrabold text-white">
                    {user ? `${user.totalXp} XP ⭐` : '我的 ›'}
                </Text>
            </Button>
            <Text className="mb-4 block text-3xl leading-tight font-extrabold">今天想闯哪一关？</Text>
            <CreateQuizForm />
            <View className="mt-6 rounded-2xl border border-solid border-line bg-paper px-4 py-3">
                <View className="flex flex-wrap items-center justify-between gap-2">
                    <Text className={cn('text-sm', state.status === 'failed' ? 'text-danger' : 'text-muted')}>{statusText[state.status]}</Text>
                    <Button
                        className="m-0 flex min-h-8 w-fit max-w-full items-center justify-center gap-2 rounded-full border border-solid border-line bg-paper px-3 py-1 text-center text-xs leading-tight font-extrabold text-muted [&[disabled]]:text-muted! [&[disabled]]:opacity-55"
                        disabled={state.status === 'checking' || undefined}
                        onClick={retry}
                    >
                        重新检查
                    </Button>
                </View>
                {state.status === 'failed' ? <Text className="mt-2 block text-sm text-danger">{state.message}</Text> : null}
                {state.status === 'failed' && state.requestId ? (
                    <Text className="mt-1 block text-xs break-all text-muted">请求 ID {state.requestId}</Text>
                ) : null}
            </View>
        </PageLayout>
    );
}
