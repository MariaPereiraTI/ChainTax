import { fireEvent, render, screen } from '@testing-library/react-native';
import { Linking } from 'react-native';

import AboutScreen from '@/app/about';

jest.mock('expo-router', () => ({ Stack: { Screen: () => null } }));

describe('AboutScreen', () => {
  it('says what ChainTax never does and that it is not advice', async () => {
    await render(<AboutScreen />);

    expect(screen.getByText(/never asks for your private key or seed phrase/)).toBeOnTheScreen();
    expect(screen.getByText('Not tax, legal or financial advice')).toBeOnTheScreen();
  });

  it('credits CoinGecko and says where the answers go', async () => {
    await render(<AboutScreen />);

    expect(screen.getByText('CoinGecko')).toBeOnTheScreen();
    expect(screen.getByText(/sends them to the ChainTax API, which keeps nothing/)).toBeOnTheScreen();
  });

  it('opens the source only when the link is tapped', async () => {
    const open = jest.spyOn(Linking, 'openURL').mockResolvedValue();
    await render(<AboutScreen />);
    expect(open).not.toHaveBeenCalled();

    await fireEvent.press(screen.getByText('View the source on GitHub'));

    expect(open).toHaveBeenCalledWith('https://github.com/MariaPereiraTI/ChainTax');
  });
});
