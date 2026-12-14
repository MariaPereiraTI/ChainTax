import { fireEvent, render, screen } from '@testing-library/react-native';

import AddressEntryScreen from '@/app/index';

const mockPush = jest.fn();

jest.mock('expo-router', () => ({
  useRouter: () => ({ push: mockPush }),
}));

jest.mock('expo-clipboard', () => ({
  getStringAsync: jest.fn().mockResolvedValue(''),
}));

const VALID_ADDRESS = 'EPjFWdd5AufqSSqeM2qN1xzybapC8G4wEGGkZwyTDt1v';

beforeEach(() => mockPush.mockClear());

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

test('opens the About screen', async () => {
  await render(<AddressEntryScreen />);

  await fireEvent.press(screen.getByText('About ChainTax'));

  expect(mockPush).toHaveBeenCalledWith('/about');
});
