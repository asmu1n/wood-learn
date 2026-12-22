import { Button, Text, View } from '@tarojs/components';
import Taro, { useDidShow } from '@tarojs/taro';
import { useRef, useState } from 'react';

import { PageLayout } from '@/components/page_layout';
import { HistoryList } from '@/features/history/history_list';
import { getProfile, type Profile } from '@/features/profile/api';
import { ProfileCard } from '@/features/profile/profile_card';

import './index.css';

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
        <PageLayout header="PROFILE / 个人中心">
            <View className="mt-6 grid grid-cols-1 gap-8 wide:mt-12 wide:grid-cols-[minmax(18rem,2fr)_minmax(0,3fr)] wide:gap-12">
                <View>
                    {profile ? (
                        <ProfileCard key={profile.id} profile={profile} onSaved={saveProfile} />
                    ) : (
                        <View>
                            <Text className="block text-2xl leading-[var(--leading-heading)] font-black">学习档案</Text>
                            <Text className="my-4 block text-sm" aria-live="polite">
                                {loading ? '正在加载账号…' : error || '登录后可查看闯关进度'}
                            </Text>
                            {!loading ? (
                                <Button
                                    className="sleeve-button w-full rule-strong bg-sleeve-ink text-sleeve-paper"
                                    onClick={() => void loadProfile()}
                                >
                                    {error ? '重新登录' : '微信登录'}
                                </Button>
                            ) : null}
                        </View>
                    )}
                    <Button
                        className="sleeve-button sleeve-action justify-between rule-strong px-4"
                        onClick={() => Taro.navigateTo({ url: '/pages/knowledge/index' })}
                    >
                        <Text>我的知识库</Text>
                        <Text aria-hidden>↗</Text>
                    </Button>
                </View>
                {profile ? (
                    <HistoryList key={profile.id} userId={profile.id} revision={historyRevision} />
                ) : (
                    <View className="profile-cover m-auto aspect-10/7 w-[75%] max-w-88 wide:w-full wide:max-w-136" aria-hidden />
                )}
            </View>
        </PageLayout>
    );
}
