import { Button, Text, View } from '@tarojs/components';
import Taro, { useDidShow } from '@tarojs/taro';
import { useRef, useState } from 'react';

import { PageLayout } from '@/components/page-layout';
import { HistoryList } from '@/features/history/history-list';
import { getProfile, type Profile } from '@/features/profile/api';
import { ProfileCard } from '@/features/profile/profile-card';

export default function ProfilePage() {
    const [profile, setProfile] = useState<Profile>();
    const [loading, setLoading] = useState(false);
    const [error, setError] = useState('');
    const [historyRevision, setHistoryRevision] = useState(0);
    const loadingProfile = useRef(false);
    const profileEdits = useRef(0);

    async function loadProfile() {
        if (loadingProfile.current) {
            return;
        }
        loadingProfile.current = true;
        const revision = profileEdits.current;
        setLoading(true);
        setError('');

        try {
            const next = await getProfile();
            if (revision === profileEdits.current) {
                setProfile(next);
            }
            setHistoryRevision((previous) => previous + 1);
        } catch (cause) {
            if (revision === profileEdits.current) {
                setProfile(undefined);
                setError(cause instanceof Error ? cause.message : '登录失败，请重试');
            }
        } finally {
            loadingProfile.current = false;
            setLoading(false);
        }
    }

    function saveProfile(value: Profile) {
        profileEdits.current++;
        setProfile(value);
    }

    useDidShow(() => void loadProfile());

    return (
        <PageLayout>
            {profile ? (
                <ProfileCard key={profile.id} profile={profile} onSaved={saveProfile} />
            ) : (
                <View className="study-panel mb-3">
                    <Text className="block text-sm text-ink">{loading ? '正在加载账号' : error || '登录后可查看闯关进度'}</Text>
                    {loading ? null : (
                        <Button className="study-button study-button-primary mt-3" onClick={() => void loadProfile()}>
                            微信登录
                        </Button>
                    )}
                </View>
            )}
            <Button
                className="study-panel m-0 flex w-full items-center justify-between gap-3 text-left text-base leading-normal font-bold"
                onClick={() => Taro.navigateTo({ url: '/pages/knowledge/index' })}
            >
                <Text>📚 我的知识库</Text>
                <Text aria-hidden className="text-lg text-accent-ink">
                    ›
                </Text>
            </Button>
            {profile ? <HistoryList key={profile.id} userId={profile.id} revision={historyRevision} /> : null}
        </PageLayout>
    );
}
