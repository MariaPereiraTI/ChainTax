import { fireEvent, render, screen } from '@testing-library/react-native';

import AddressEntryScreen from '@/app/index';
import { SAMPLE_WALLET_ADDRESS } from '@/api/sample-data';

const mockPush = jest.fn();

jest.mock('expo-router', () => ({
  useRouter: () => ({ push: mockPush }),
}));

jest.mock('expo-clipboard', () => ({
  getStringAsync: jest.fn().mockResolvedValue(''),
}));

const VALID_ADDRESS = 'EPjFWdd5AufqSSqeM2qN1xzybapC8G4wEGGkZwyTDt1v';

const ENV_KEYS = ['EXPO_PUBLIC_CHAINTAX_SAMPLE_DATA', 'EXPO_PUBLIC_CHAINTAX_DEMO_WALLET'] as const;
const savedEnv = Object.fromEntries(ENV_KEYS.map((key) => [key, process.env[key]]));

beforeEach(() => {
  mockPush.mockClear();
  ENV_KEYS.forEach((key) => delete process.env[key]);
});

afterAll(() => {
  ENV_KEYS.forEach((key) => {
    if (savedEnv[key] === undefined) delete process.env[key];
    else process.env[key] = savedEnv[key];
  });
});

test('shows the read-only notice', async () => {
  await render(<AddressEntryScreen />);

  expect(screen.getByText(/never asks for your private key/)).toBeOnTheScreen();
});

test('opens the timeline for a valid address', async () => {
  await render(<AddressEntryScreen />);

  await fireEvent.changeText(screen.getByLabelText('Wallet address'), ` ${VALID_ADDRESS} `);
  await fireEvent.press(screen.getByText('View timeline'));

  expect(mockPush).toHaveBeenCalledWith({
    pathname: '/wallet/[address]',
    params: { address: VALID_ADDRESS },
  });
});

test('never sends an invalid address to the API', async () => {
  await render(<AddressEntryScreen />);

  await fireEvent.changeText(screen.getByLabelText('Wallet address'), '0x52908400098527886E0F7030069857D2E4169EE7');
  await fireEvent.press(screen.getByText('View timeline'));

  expect(screen.getByText(/characters base58 does not use/)).toBeOnTheScreen();
  expect(mockPush).not.toHaveBeenCalled();
});

describe('example wallet', () => {
  test('offers no example when no demo wallet is configured', async () => {
    await render(<AddressEntryScreen />);

    expect(screen.queryByText('Try the demo wallet')).toBeNull();
  });

  test('opens the configured demo wallet in one tap', async () => {
    process.env.EXPO_PUBLIC_CHAINTAX_DEMO_WALLET = VALID_ADDRESS;
    await render(<AddressEntryScreen />);

    await fireEvent.press(screen.getByText('Try the demo wallet'));

    expect(mockPush).toHaveBeenCalledWith({ pathname: '/wallet/[address]', params: { address: VALID_ADDRESS } });
  });

  test('ignores a demo wallet that is not a valid address', async () => {
    process.env.EXPO_PUBLIC_CHAINTAX_DEMO_WALLET = 'not-an-address';
    await render(<AddressEntryScreen />);

    expect(screen.queryByText('Try the demo wallet')).toBeNull();
  });

  test('offers the sample wallet in sample mode', async () => {
    process.env.EXPO_PUBLIC_CHAINTAX_SAMPLE_DATA = 'true';
    await render(<AddressEntryScreen />);

    await fireEvent.press(screen.getByText('Try a sample wallet'));

    expect(mockPush).toHaveBeenCalledWith({
      pathname: '/wallet/[address]',
      params: { address: SAMPLE_WALLET_ADDRESS },
    });
  });
});

test('shows an example of the timeline and says it is not real data', async () => {
  await render(<AddressEntryScreen />);

  expect(screen.getByText('What you will see')).toBeOnTheScreen();
  expect(screen.getByText(/This is an example, not real data/)).toBeOnTheScreen();
  expect(screen.getByText('Swap')).toBeOnTheScreen();
});
