import { useQuery } from '@tanstack/react-query'
import { Link } from '@tanstack/react-router'
import {
  ImageIcon,
  Clapperboard,
  Network,
  FileText,
  Workflow,
  AudioLines,
  ScanEye,
  ArrowRight,
  ArrowUpRight,
  BookOpen,
} from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { useAuthStore } from '@/stores/auth-store'
import { api, CALLER_HANDLED_REQUEST_CONFIG } from '@/lib/api'
import { ModelIcon } from '@/lib/model-icon'
import { LanguageSwitcher } from '@/components/language-switcher'
import { ProjectAttribution } from '@/components/layout/components/footer'
import { ProfileDropdown } from '@/components/profile-dropdown'
import { ThemeSwitch } from '@/components/theme-switch'
import { getPricing } from '@/features/pricing/api'
import { ApiExample } from './api-example'
import logoUrl from './logo.svg'
import './portal.css'

/**
 * e-flowcode 营销门户首页 (替代旧版「未登录直接弹 sign-in」流程)
 *
 * - 渲染于 / 路由,无论是否登录都可见。
 * - 与 new-api 默认壳 __root.tsx 共存:壳只有 NavigationProgress + Toaster,
 *   不会注入额外顶栏,所以 portal 自带 nav 不冲突。
 * - 所有样式作用在 .portal-root 父选择器下,不污染其它路由。
 */

const DOCS_URL = 'https://e-flowcode.cc/docs/'

const brands = [
  ['OpenAI', 'OpenAI'],
  ['Claude', 'Claude.Color'],
  ['Gemini', 'Gemini.Color'],
  ['DeepSeek', 'DeepSeek.Color'],
  ['Qwen', 'Qwen.Color'],
] as const

// 首屏数据行：模型数取公开模型广场，可用率取公开分组状态（按真实流量统计）。
// 任一接口失败或无数据时对应项直接不显示，不放占位假数字。
function usePortalStats() {
  const viewerId = useAuthStore((state) => state.auth.user?.id)
  const models = useQuery({
    queryKey: ['portal', 'model-count', viewerId ?? null],
    queryFn: async () =>
      (await getPricing(CALLER_HANDLED_REQUEST_CONFIG)).data?.length ?? 0,
    staleTime: 5 * 60_000,
    retry: false,
  })
  const availability = useQuery({
    queryKey: ['portal', 'availability'],
    queryFn: async () => {
      const res = await api.get<{
        data?: { availability_rate?: number | null }[] | null
      }>('/api/monitoring/public/groups', CALLER_HANDLED_REQUEST_CONFIG)
      const rates = (res.data.data ?? [])
        .map((group) => group.availability_rate)
        .filter((rate): rate is number => rate != null && rate >= 0)
      if (rates.length === 0) return null
      return rates.reduce((sum, rate) => sum + rate, 0) / rates.length
    },
    staleTime: 5 * 60_000,
    retry: false,
  })
  return { modelCount: models.data, availability: availability.data }
}

// 矢量版 logo（线稿自带透明度），构建时作为独立静态文件输出，浏览器只解码一次。
function BrandMark() {
  return <img className='brand-mark' src={logoUrl} alt='' />
}

// 首屏右侧的大幅 logo：CSS mask-image 直接用矢量线稿的透明度做遮罩，
// 底下铺主题渐变，线条就是渐变色。不用 SVG 滤镜，也不用模糊，滚动不卡。
function LogoArt() {
  return (
    <div className='logo-art' aria-hidden='true'>
      <div
        className='logo-art-ink'
        style={{ ['--logo-url' as string]: `url("${logoUrl}")` }}
      />
    </div>
  )
}

export function Portal() {
  const { t } = useTranslation()
  const user = useAuthStore((state) => state.auth.user)
  const { modelCount, availability } = usePortalStats()

  const workshops = [
    {
      href: 'https://e-flowcode.cc/image-web/',
      tone: 'tone-image',
      icon: ImageIcon,
      name: t('Image Studio'),
      desc: t('Generate images from a prompt or edit a reference photo.'),
    },
    {
      href: 'https://e-flowcode.cc/video-web/',
      tone: 'tone-video',
      icon: Clapperboard,
      name: t('Video Studio'),
      desc: t('Turn a prompt or a still image into a video.'),
    },
    {
      href: 'https://e-flowcode.cc/canvas-web/',
      tone: 'tone-canvas',
      icon: Workflow,
      name: t('Canvas Studio'),
      desc: t('Connect images and prompts on a canvas to try variations.'),
    },
    {
      href: 'https://e-flowcode.cc/voice-web/',
      tone: 'tone-voice',
      icon: AudioLines,
      name: t('Voice Studio'),
      desc: t('Choose a voice and turn a script into audio.'),
    },
    {
      href: 'https://e-flowcode.cc/omni-web/',
      tone: 'tone-omni',
      icon: ScanEye,
      name: t('Multimodal Studio'),
      desc: t('Ask questions about images, audio and videos.'),
    },
    {
      href: 'https://e-flowcode.cc/diagram-web/',
      tone: 'tone-diagram',
      icon: Network,
      name: t('Diagram Studio'),
      desc: t('Turn an outline into a flowchart or hierarchy.'),
    },
    {
      href: 'https://e-flowcode.cc/docx-web/',
      tone: 'tone-docx',
      icon: FileText,
      name: t('Document Studio'),
      desc: t('Format a Word document by describing the layout.'),
    },
  ] as const

  const stats = [
    modelCount ? { value: `${modelCount}`, label: t('Models') } : null,
    availability != null
      ? { value: `${availability.toFixed(1)}%`, label: t('Availability') }
      : null,
    { value: `${workshops.length}`, label: t('Creative studios') },
  ].filter((item) => item !== null)

  return (
    <div className='portal-root'>
      <LogoArt />
      {/* ───────── nav ───────── */}
      <nav className='top'>
        <div className='nav-inner'>
          <Link to='/' className='brand'>
            <BrandMark />
            <span className='brand-name'>e-flowcode</span>
          </Link>
          <div />
          <div className='nav-links'>
            <Link to='/pricing' className='nav-link'>
              {t('Model Square')}
            </Link>
            <Link to='/leaderboard' className='nav-link'>
              {t('Leaderboard')}
            </Link>
            <Link to='/dashboard' className='nav-link'>
              {t('Console')}
            </Link>
            <a
              className='nav-link'
              href={DOCS_URL}
              target='_blank'
              rel='noopener noreferrer'
            >
              {t('Docs')}
            </a>
          </div>
          <div className='theme-picker-slot flex items-center'>
            <LanguageSwitcher />
            <ThemeSwitch />
          </div>
          {/* 与 AppHeader 一致：已登录显示头像菜单，访客才显示注册/登录入口 */}
          {user ? (
            <div className='nav-account'>
              <ProfileDropdown />
            </div>
          ) : (
            <Link to='/sign-in' className='nav-cta'>
              {t('Sign in')}
            </Link>
          )}
        </div>
      </nav>

      {/* ───────── hero ───────── */}
      <section className='hero'>
        <div className='hero-l'>
          <span className='hero-eyebrow'>
            <span className='dot' aria-hidden='true' />
            {t('OpenAI-compatible API')}
          </span>
          <h1 className='hero-title'>
            {t('Leading AI models,')}
            <br />
            <em>{t('one API.')}</em>
          </h1>
          <p className='hero-intro'>
            {t(
              'Use one API key to switch between models for chat, coding and image generation.'
            )}
          </p>
          <div className='hero-ctas'>
            <Link to='/dashboard' className='btn btn-primary'>
              {t('Get Started')}
              <ArrowRight size={18} />
            </Link>
            <a
              className='btn btn-ghost'
              href={DOCS_URL}
              target='_blank'
              rel='noopener noreferrer'
            >
              {t('Read the docs')}
            </a>
          </div>
          <dl className='hero-stats'>
            {stats.map((item) => (
              <div key={item.label}>
                <dt>{item.label}</dt>
                <dd>{item.value}</dd>
              </div>
            ))}
          </dl>
        </div>

        <ApiExample />
      </section>

      <div className='model-strip'>
        <ul>
          {brands.map(([name, icon]) => (
            <li key={name}>
              <span aria-hidden='true'>
                <ModelIcon candidates={[icon]} size={22} />
              </span>
              {name}
            </li>
          ))}
        </ul>
        <Link to='/pricing'>
          {t('All Models')}
          <ArrowRight size={16} />
        </Link>
      </div>

      {/* ───────── 工坊 ───────── */}
      <section className='studios' id='studios'>
        <div className='section-head'>
          <span className='section-kicker'>{t('Creative studios')}</span>
          <h2 className='section-h'>
            {t('Create with AI, no code required.')}
          </h2>
        </div>
        <div className='studio-grid'>
          {workshops.map((w) => {
            const Icon = w.icon
            return (
              <a
                key={w.href}
                href={w.href}
                className={`studio ${w.tone}`}
                target='_blank'
                rel='noopener noreferrer'
              >
                <span className='studio-icon' aria-hidden='true'>
                  <Icon size={22} strokeWidth={1.8} />
                </span>
                <h3 className='studio-name'>{w.name}</h3>
                <p className='studio-desc'>{w.desc}</p>
                <ArrowUpRight
                  className='studio-arrow'
                  size={18}
                  aria-hidden='true'
                />
              </a>
            )
          })}
          <a
            href={DOCS_URL}
            className='studio studio-docs'
            target='_blank'
            rel='noopener noreferrer'
          >
            <span className='studio-icon' aria-hidden='true'>
              <BookOpen size={22} strokeWidth={1.8} />
            </span>
            <h3 className='studio-name'>{t('Build your own app')}</h3>
            <p className='studio-desc'>
              {t('Call any model with the OpenAI SDK in a few lines.')}
            </p>
            <ArrowUpRight
              className='studio-arrow'
              size={18}
              aria-hidden='true'
            />
          </a>
        </div>
      </section>

      <footer className='portal-foot'>
        <div className='foot-brand'>
          <BrandMark />
          <span>e-flowcode</span>
        </div>
        {/* AGPL 署名每页可见，门户也不例外 */}
        <ProjectAttribution currentYear={new Date().getFullYear()} />
      </footer>
    </div>
  )
}
