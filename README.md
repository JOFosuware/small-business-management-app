# Small Business Management App

This is a web-based application designed to help small businesses manage their inventory, customers, sales, and payments. The application is built with Go and uses a PostgreSQL database.

## Table of Contents

- [Features](#features)
- [Technologies Used](#technologies-used)
- [Project Structure](#project-structure)
- [Getting Started](#getting-started)
  - [Prerequisites](#prerequisites)
  - [Installation](#installation)
- [Usage](#usage)
- [API Endpoints](#api-endpoints)
- [Database Schema](#database-schema)
- [Contributing](#contributing)
- [License](#license)

## Features

*   **User Management:** Secure user authentication with login, logout, and password reset functionality.
    New accounts receive a unique, generated temporary password shown once to the administrator;
    users must change it at first sign-in. Deliver temporary passwords through a separate secure channel.
*   **Product Management:** Easily add, edit, delete, and search for products in your inventory.
*   **Inventory Control:** Keep track of stock levels and increase product quantities as needed.
*   **Customer & Contract Management:** Manage customer information and contracts, including witness details for agreements.
*   **Sales & Payments:**
    *   Record purchases made by customers.
    *   Handle payments for items bought on credit.
    *   Generate receipts for transactions.
*   **API:** A RESTful API to manage and retrieve data for customers, products, and payments.

## Technologies Used

*   **Backend:** Go
*   **Frontend:** Go Templates, JavaScript, jQuery, Bootstrap
*   **Database:** PostgreSQL
*   **Routing:** Chi router
*   **Session Management:** SCS
*   **Database Migrations:** SQL migration files

## Project Structure

```
.
├── cmd
│   ├── api         # Main application for the API
│   └── web         # Main application for the web frontend
├── internal        # Internal application logic
│   ├── config      # Application configuration
│   ├── driver      # Database driver
│   ├── forms       # Form validation
│   ├── handlers    # HTTP handlers
│   ├── helpers     # Helper functions
│   ├── models      # Application data models
│   ├── render      # Template rendering
│   └── repository  # Database repository
├── migrations      # Database migrations
├── static          # Static assets (CSS, JS, images)
└── templates       # HTML templates
```

## Getting Started

### Prerequisites

*   Go (version 1.20 or higher)
*   GNU Make
*   PostgreSQL

### Installation

1.  **Clone the repository:**
    ```bash
    git clone https://github.com/jofosuware/small-business-management-app.git
    cd small-business-management-app
    ```

2.  **Set up the database:**
    *   Create a PostgreSQL database.
    *   For local development, copy `.env.example` to `.env` and set `DB_PASSWORD`, `API_TOKEN`, and `SETUP_TOKEN`. The application loads `.env` when either server starts; variables already set in the process environment take precedence. `.env` is ignored by Git. `make start` runs both services with `-production=false`, using the local PostgreSQL defaults. `DATABASE_URL`, when set, takes precedence over those defaults.
    *   For production, configure `DATABASE_URL` and the other secrets through your deployment environment or secret manager, not a committed `.env` file. The application no longer contains a fallback database password.
    *   Apply the database migrations located in the `/migrations` directory to set up the required tables.
    *   For an existing installation, also apply the migrations
        `20261118135800_add_customer_next_payment_date` and
        `20261118135900_use_exact_currency_columns` and
        `20261118140000_require_existing_users_to_reset_password` before running the updated application.
        The first records recurring contract due dates (backfilled one month after the latest recorded
        payment, or after contract creation if there are no payments); the second stores currency with
        two-decimal precision; the third requires existing accounts to change their password at next sign-in.
    *   To bootstrap the first superuser, set a random `SETUP_TOKEN` of at least 32 characters and
        POST the signup fields to `/developer` with that value in the `X-Setup-Token` header. Unset
        `SETUP_TOKEN` immediately after setup. Once a user exists, the endpoint refuses further setup.
    *   Set `API_TOKEN` to a random secret of at least 32 characters for the standalone API service.
        External clients must send an `Authorization` header with the Bearer scheme and configured
        token value. Do not expose this token in browser JavaScript; the web interface uses its
        authenticated session for same-origin `/api` requests.
    *   Rotate any database or other operational credentials that were ever committed to Git history.
        Revoke the old credentials at their provider, issue replacements, update deployment secrets
        such as `DATABASE_URL`/`DB_PASSWORD`, and redeploy. Removing a secret from the current source
        or rewriting Git history does not invalidate the old credential.

3.  **Build and run the application (Windows or Linux):**
    *   The `Makefile` contains commands to build and run the application. On Windows, install GNU Make and use PowerShell; builds produce `.exe` files.
    *   Use `make build_back` to build the backend API.
    *   Use `make build_front` to build the frontend web server.
    *   Use `make start` to start both the backend and frontend servers.

## Usage

Once the application is running, you can access the web interface by navigating to `http://localhost:8080` in your browser. The standalone API is available at `http://localhost:8081` and requires the `API_TOKEN` bearer credential. Browser requests made by the web interface use its authenticated session instead.

## API Endpoints

The following are the main API endpoints available on the standalone API service. All require an
`Authorization` header using the Bearer scheme and configured `API_TOKEN`. The web UI also exposes
these routes on its own origin and requires an authenticated web session.

*   `POST /api/customer-debt/{id}`: Get the debt for a specific customer.
*   `GET /api/owing-today`: Get a list of customers who have payments due today.
*   `GET /api/list-products/{page}`: Get a paginated list of products.
*   `GET /api/list-customers/{page}`: Get a paginated list of customers.
*   `GET /api/list-payments/{page}`: Get a paginated list of payments.
*   `GET /api/list-purchases/{page}`: Get a paginated list of purchases.

## Database Schema

The database schema is defined by the SQL migration files in the `/migrations` directory. These files describe the creation and modification of the database tables.